package builder

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"go.uber.org/zap"

	"wct/internal/config"
	"wct/internal/model"
	"wct/internal/session"
)

const (
	buildLogDir   = ".wct/logs"
	maxLogLineLen = 8192
)

// BuildStatus 返回当前构建信息。
func (s *Service) BuildStatus(e *session.Entry) model.BuildInfo {
	e.Lock()
	defer e.Unlock()
	return e.S.Build
}

// BuildLog 读取构建日志尾部（tail<=0 时默认最后 2000 行）。
func (s *Service) BuildLog(e *session.Entry, tail int) (string, error) {
	if tail <= 0 {
		tail = 2000
	}
	e.Lock()
	workDir := e.S.WorkDir
	rel := e.S.Build.LogFile
	logPath := e.BuildLogPath
	e.Unlock()
	if logPath == "" && rel != "" && workDir != "" {
		logPath = filepath.Join(workDir, filepath.FromSlash(rel))
	}
	if logPath == "" {
		return "", nil
	}
	return tailLines(logPath, tail)
}

func tailLines(path string, n int) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	defer f.Close()
	// 读取全部再截取最后 n 行（日志通常几 MB 以内）
	b, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	if len(lines) == 1 && lines[0] == "" {
		return "", nil
	}
	return strings.Join(lines, "\n") + "\n", nil
}

// BuildStart 校验并启动一次构建。成功后立即返回，构建在后台进行。
func (s *Service) BuildStart(e *session.Entry) (*model.SessionView, error) {
	s.buildMu.Lock()
	if s.shuttingDown {
		s.buildMu.Unlock()
		return nil, model.ErrConflict("BUILD_IN_PROGRESS", "服务正在关闭，无法开始新的编译")
	}
	if s.building {
		busy := s.buildSession
		s.buildMu.Unlock()
		return nil, model.ErrConflict("BUILD_IN_PROGRESS", "已有编译任务进行中，请稍候").WithDetails(map[string]any{"sessionId": busy})
	}

	e.Lock()
	sess := e.S
	if e.Preparing {
		e.Unlock()
		s.buildMu.Unlock()
		return nil, model.ErrConflict("SESSION_NOT_READY", "会话正在准备中，请稍候")
	}
	if sess.WorkDir == "" || sess.MaxStep < 1 {
		e.Unlock()
		s.buildMu.Unlock()
		return nil, model.ErrConflict("SESSION_NOT_READY", "会话尚未准备完成")
	}
	if e.Building {
		e.Unlock()
		s.buildMu.Unlock()
		return nil, model.ErrConflict("BUILD_IN_PROGRESS", "已有编译任务进行中，请稍候").WithDetails(map[string]any{"sessionId": sess.ID})
	}
	if sess.MaxStep < 4 {
		e.Unlock()
		s.buildMu.Unlock()
		return nil, model.ErrConflict("STEP_PREREQUISITE", "请先完成第四步「配置固件」后再开始编译")
	}

	workDir := sess.WorkDir
	profile := sess.Profile
	packagesParam := sess.PackagesParam()
	filesDir := filepath.Join(workDir, "files")
	binDir := filepath.Join(workDir, "bin")
	cfg := sess.Config
	rootfsPartsize := cfg.RootfsPartsize
	if rootfsPartsize <= 0 {
		rootfsPartsize = model.DefaultRootfsPartsize
	}
	// 校验自定义包文件与记录一致
	for _, c := range sess.Software.Custom {
		st, err := os.Stat(filepath.Join(workDir, "packages", c.FileName))
		if err != nil || !st.Mode().IsRegular() {
			e.Unlock()
			s.buildMu.Unlock()
			return nil, model.NewError(409, "STEP_PREREQUISITE", "自定义软件包 %s 的文件缺失，请重新上传或删除该包", c.Package)
		}
	}
	e.Unlock()

	// 修复已解压工作区中可能残留的失效宿主工具链接（兼容旧版本解压的工作区）
	if err := repairImageBuilderHostTools(workDir); err != nil {
		s.Log.Warn("修复 ImageBuilder 宿主工具链接失败", zap.String("workDir", workDir), zap.Error(err))
	}

	// 编译前按最新配置重新生成 99-wct-config（确保 0755）
	if err := WriteUCIScript(workDir, cfg); err != nil {
		s.buildMu.Unlock()
		return nil, model.ErrInternal("生成配置脚本失败：%v", err)
	}

	// 清空 bin/，避免旧产物混入
	if err := clearDirContents(binDir); err != nil {
		s.buildMu.Unlock()
		return nil, model.ErrInternal("清空输出目录失败：%v", err)
	}

	// 准备日志文件
	started := time.Now()
	logDir := filepath.Join(workDir, buildLogDir)
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		s.buildMu.Unlock()
		return nil, model.ErrInternal("创建日志目录失败：%v", err)
	}
	logName := "build-" + started.Format("20060102-150405") + ".log"
	logPath := filepath.Join(logDir, logName)
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		s.buildMu.Unlock()
		return nil, model.ErrInternal("创建构建日志失败：%v", err)
	}

	jobs := s.Cfg.Build.Jobs
	if jobs <= 0 {
		jobs = 4
	}
	args := []string{
		fmt.Sprintf("-j%d", jobs),
		"image",
		"PROFILE=" + profile,
		"PACKAGES=" + packagesParam,
		"FILES=" + filesDir,
		"ROOTFS_PARTSIZE=" + strconv.Itoa(rootfsPartsize),
		"BIN_DIR=" + binDir,
	}
	cmd := exec.Command("make", args...)
	cmd.Dir = workDir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	pr, pw, err := os.Pipe()
	if err != nil {
		_ = logFile.Close()
		s.buildMu.Unlock()
		return nil, model.ErrInternal("创建输出管道失败：%v", err)
	}
	cmd.Stdout = pw
	cmd.Stderr = pw

	e.Lock()
	if e.Building {
		e.Unlock()
		_ = pw.Close()
		_ = pr.Close()
		_ = logFile.Close()
		s.buildMu.Unlock()
		return nil, model.ErrConflict("BUILD_IN_PROGRESS", "已有编译任务进行中，请稍候").WithDetails(map[string]any{"sessionId": sess.ID})
	}
	e.Building = true
	e.BuildLogPath = logPath
	e.BuildCmd = cmd
	startedStr := started.UTC().Format(time.RFC3339)
	e.S.Build = model.BuildInfo{
		State:     "running",
		ExitCode:  nil,
		StartedAt: startedStr,
		EndedAt:   "",
		LogFile:   filepath.ToSlash(filepath.Join(buildLogDir, logName)),
		Copied:    []string{},
	}
	_ = e.Save()
	view := e.View()
	e.Unlock()

	s.building = true
	s.buildSession = sess.ID
	s.buildCmd = cmd
	done := make(chan struct{})
	s.buildDone = done
	s.buildMu.Unlock()

	// 命令回显写日志并推送
	cmdline := "make " + strings.Join(args, " ")
	writeLog := func(line string) {
		_, _ = logFile.WriteString(line + "\n")
	}

	s.emit(e, "build/started", map[string]any{
		"state":     "running",
		"startedAt": startedStr,
		"command":   cmdline,
		"logFile":   filepath.ToSlash(filepath.Join(buildLogDir, logName)),
	})

	go func() {
		defer close(done)
		defer func() {
			_ = pr.Close()
			_ = logFile.Close()
		}()
		writeLog("$ " + cmdline)
		s.emit(e, "build/log", map[string]any{"line": "$ " + cmdline})

		startErr := cmd.Start()
		// 父进程必须关闭写端，读端才能收到 EOF
		_ = pw.Close()

		exitCode := -1
		var runErr error
		if startErr == nil {
			// 按行读取合并后的 stdout/stderr
			reader := bufio.NewReaderSize(pr, 64*1024)
			for {
				line, tooLong, rerr := readLineLimited(reader, maxLogLineLen)
				if len(line) > 0 || tooLong {
					if tooLong {
						line += " …[行过长已截断]"
					}
					writeLog(line)
					s.emit(e, "build/log", map[string]any{"line": line})
				}
				if rerr != nil {
					break
				}
			}
			runErr = cmd.Wait()
			if runErr == nil {
				exitCode = 0
			} else if cmd.ProcessState != nil {
				if ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
					exitCode = 128 + int(ws.Signal())
				} else {
					exitCode = cmd.ProcessState.ExitCode()
					if exitCode < 0 {
						exitCode = 1
					}
				}
			} else {
				exitCode = 127
			}
		} else {
			exitCode = 127
			msg := "启动 make 失败：" + startErr.Error()
			writeLog(msg)
			s.emit(e, "build/log", map[string]any{"line": msg})
		}

		ended := time.Now()
		durationMs := ended.Sub(started).Milliseconds()
		ok := startErr == nil && runErr == nil && exitCode == 0

		var copied []string
		if ok {
			copied, err = copyProducts(binDir, config.ImagesDir)
			if err != nil {
				ok = false
				msg := "复制产物到 " + config.ImagesDir + " 失败：" + err.Error()
				writeLog(msg)
				s.emit(e, "build/log", map[string]any{"line": msg})
				if exitCode == 0 {
					exitCode = 1
				}
				copied = []string{}
			} else {
				writeLog(fmt.Sprintf("已将 %d 个产物复制到 %s", len(copied), config.ImagesDir))
			}
		}
		if !ok && runErr != nil {
			writeLog(fmt.Sprintf("编译失败，退出码 %d：%v", exitCode, runErr))
		} else if !ok && startErr != nil {
			writeLog(fmt.Sprintf("编译失败，退出码 %d", exitCode))
		}

		state := "failed"
		if ok {
			state = "success"
		}
		code := exitCode
		e.Lock()
		e.S.Build.State = state
		e.S.Build.ExitCode = &code
		e.S.Build.EndedAt = ended.UTC().Format(time.RFC3339)
		e.S.Build.DurationMs = durationMs
		if copied == nil {
			copied = []string{}
		}
		e.S.Build.Copied = copied
		if ok && e.S.MaxStep < 5 {
			e.S.MaxStep = 5
		}
		e.Building = false
		e.BuildCmd = nil
		_ = e.Save()
		e.Unlock()

		s.emit(e, "build/done", map[string]any{
			"ok":         ok,
			"exitCode":   code,
			"durationMs": durationMs,
			"copied":     copied,
		})
		s.Log.Info("构建结束",
			zap.String("sessionId", sess.ID),
			zap.Bool("ok", ok),
			zap.Int("exitCode", code),
			zap.Int64("durationMs", durationMs),
			zap.Int("copied", len(copied)),
		)

		s.buildMu.Lock()
		s.building = false
		s.buildSession = ""
		s.buildCmd = nil
		s.buildCancel = nil
		s.buildDone = nil
		s.buildMu.Unlock()
	}()

	return view, nil
}

// readLineLimited 读取一行，超长部分丢弃并标记 tooLong。
func readLineLimited(r *bufio.Reader, max int) (line string, tooLong bool, err error) {
	var buf bytes.Buffer
	for {
		frag, isPrefix, rerr := r.ReadLine()
		if len(frag) > 0 {
			if buf.Len() < max {
				remain := max - buf.Len()
				if len(frag) > remain {
					buf.Write(frag[:remain])
					tooLong = true
				} else {
					buf.Write(frag)
				}
			} else {
				tooLong = true
			}
		}
		if rerr != nil {
			return buf.String(), tooLong, rerr
		}
		if !isPrefix {
			return buf.String(), tooLong, nil
		}
	}
}

// isProductFile 判断 bin 目录中的文件是否属于需要复制的固件产物。
func isProductFile(name string) bool {
	lower := strings.ToLower(name)
	if lower == "profiles.json" || strings.HasSuffix(lower, ".manifest") ||
		strings.HasSuffix(lower, ".buildinfo") || strings.HasSuffix(lower, ".bom.cdx.json") {
		return false
	}
	return strings.HasSuffix(lower, ".img.gz") ||
		strings.HasSuffix(lower, ".img") ||
		strings.HasSuffix(lower, ".iso") ||
		strings.HasSuffix(lower, ".tar.gz") ||
		strings.HasSuffix(lower, ".bin") ||
		lower == "sha256sums"
}

// copyProducts 将 binDir 中的固件产物复制到 imagesDir（临时文件 + rename，覆盖同名，0644）。
func copyProducts(binDir, imagesDir string) ([]string, error) {
	ents, err := os.ReadDir(binDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	if err := os.MkdirAll(imagesDir, 0o755); err != nil {
		return nil, err
	}
	names := []string{}
	for _, ent := range ents {
		if !ent.Type().IsRegular() {
			continue
		}
		if isProductFile(ent.Name()) {
			names = append(names, ent.Name())
		}
	}
	sort.Strings(names)
	copied := []string{}
	for _, name := range names {
		if err := copyFileAtomic(filepath.Join(binDir, name), filepath.Join(imagesDir, name), 0o644); err != nil {
			return copied, fmt.Errorf("复制 %s 失败：%w", name, err)
		}
		copied = append(copied, name)
	}
	return copied, nil
}

func copyFileAtomic(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// Shutdown 在服务退出时优雅停止正在进行的构建：SIGTERM 进程组 → 5s → SIGKILL。
func (s *Service) Shutdown(timeout time.Duration) {
	s.buildMu.Lock()
	s.shuttingDown = true
	cmd := s.buildCmd
	done := s.buildDone
	s.buildMu.Unlock()
	if cmd == nil || cmd.Process == nil || done == nil {
		return
	}
	pgid := cmd.Process.Pid
	_ = syscall.Kill(-pgid, syscall.SIGTERM)
	select {
	case <-done:
		return
	case <-time.After(timeout):
	}
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
	}
}
