package builder

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"wct/internal/archive"
	"wct/internal/catalog"
	"wct/internal/config"
	"wct/internal/model"
	"wct/internal/session"
	"wct/internal/upstream"
)

const (
	sessionDirName = ".wct"
	baselineFile   = "baseline.json"
)

type Service struct {
	Cfg  *config.Config
	Log  *zap.Logger
	Up   *upstream.Client
	Cat  *catalog.Catalog
	Mgr  *session.Manager
	HTTP *http.Client

	// 全局构建槽位：同一时间只允许一个构建运行
	buildMu      sync.Mutex
	building     bool
	buildSession string
	buildCmd     *exec.Cmd
	buildCancel  context.CancelFunc
	buildDone    chan struct{}
	shuttingDown bool

	// 软件源可用包列表缓存（key: 工作目录）
	availMu sync.Mutex
	avail   map[string]availableCacheEntry
}

func NewService(cfg *config.Config, log *zap.Logger, up *upstream.Client, cat *catalog.Catalog, mgr *session.Manager) *Service {
	return &Service{
		Cfg:  cfg,
		Log:  log,
		Up:   up,
		Cat:  cat,
		Mgr:  mgr,
		HTTP: &http.Client{Timeout: 30 * time.Minute},
	}
}

// Baseline 是 ImageBuilder 解压完成后的原始快照，用于重置与软件源全量重建。
type Baseline struct {
	RepoFile    string   `json:"repoFile"`
	RepoContent string   `json:"repoContent"`
	Keys        []string `json:"keys"`
	Packages    []string `json:"packages"`
}

func baselinePath(workDir string) string {
	return filepath.Join(workDir, sessionDirName, baselineFile)
}

func ReadBaseline(workDir string) (*Baseline, error) {
	b, err := os.ReadFile(baselinePath(workDir))
	if err != nil {
		return nil, err
	}
	var bl Baseline
	if err := json.Unmarshal(b, &bl); err != nil {
		return nil, err
	}
	return &bl, nil
}

func WriteBaseline(workDir string, bl *Baseline) error {
	b, err := json.MarshalIndent(bl, "", "  ")
	if err != nil {
		return err
	}
	return session.WriteFileAtomic(baselinePath(workDir), b, 0o644)
}

// WorkDirFor 计算工作目录名：{发行版}-{版本号}-{型号}-{CRC32}。
// 各字段中不适合出现在目录名里的字符会被替换，避免路径穿越。
func WorkDirFor(source, version, profile, crc string) string {
	return filepath.Join(config.RootDir, fmt.Sprintf("%s-%s-%s-%s",
		sanitizeWorkDirPart(source), sanitizeWorkDirPart(version), sanitizeWorkDirPart(profile), crc))
}

func sanitizeWorkDirPart(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '+', r == '-':
			b.WriteRune(r)
		case r == '/', r == '\\', r == ' ', r == '\t', r == '\n', r == '\r':
			b.WriteRune('-')
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "unknown"
	}
	return out
}

// CachedArchivePath 已下载压缩包的缓存位置。
func CachedArchivePath(filename string) string {
	return filepath.Join(config.RootDir, ".cache", "downloads", filename)
}

// CRC32File 计算文件 CRC32（小写 8 位十六进制）。
func CRC32File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := crc32.NewIEEE()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%08x", h.Sum32()), nil
}

// PrepareParams 描述一次会话准备所需的输入。
type PrepareParams struct {
	Source, Version, Generation, Target, Profile, ProfileTitle string
	Snapshot                                                   bool
	Reset                                                      bool // 已存在的同名工作目录将被重置
}

// StartSession 创建内存会话并启动后台准备。返回会话条目。
func (s *Service) StartSession(p PrepareParams) (*session.Entry, string) {
	id := NewSessionID()
	gen, _ := upstream.GenerationOf(p.Version)
	now := time.Now().UTC().Format(time.RFC3339)
	lanDefault := model.LANConfig{Enabled: true, IPAddr: "192.168.1.1", Netmask: "255.255.255.0"}
	sess := &model.Session{
		ID:           id,
		Source:       p.Source,
		Version:      p.Version,
		Generation:   gen,
		Snapshot:     p.Snapshot,
		Target:       p.Target,
		Profile:      p.Profile,
		ProfileTitle: p.ProfileTitle,
		Repositories: model.Repositories{Presets: []string{}, Custom: []model.CustomSource{}},
		Software:     model.Software{Added: []string{}, Removed: []string{}, Custom: []model.CustomPackage{}},
		Config:       model.Config{LAN: lanDefault, RootfsPartsize: model.DefaultRootfsPartsize},
		MaxStep:      0,
		Build:        model.BuildInfo{State: "idle", Copied: []string{}},
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	e := &session.Entry{S: sess, Bus: session.NewBus(), Preparing: true}
	s.Mgr.Add(e)
	go s.runPrepare(e)
	return e, id
}

func (s *Service) emit(e *session.Entry, etype string, data any) {
	e.Bus.Publish(etype, data)
}

type prepareProgress struct {
	Phase    string `json:"phase"`
	Received int64  `json:"received"`
	Total    int64  `json:"total"`
	Percent  int    `json:"percent"`
}

func (s *Service) failPrepare(e *session.Entry, err error) {
	me := toModelError(err)
	e.Lock()
	e.Preparing = false
	e.PrepareError = me.Message
	e.PrepareCode = me.Code
	e.Unlock()
	s.emit(e, "prepare/error", map[string]any{"code": me.Code, "message": me.Message})
	s.Log.Error("会话准备失败", zap.String("sessionId", e.S.ID), zap.String("code", me.Code), zap.String("error", me.Message))
}

func toModelError(err error) *model.Error {
	if err == nil {
		return nil
	}
	var me *model.Error
	if errors.As(err, &me) {
		return me
	}
	return model.ErrInternal("%v", err)
}

func (s *Service) runPrepare(e *session.Entry) {
	s.emit(e, "prepare/start", map[string]any{"sessionId": e.S.ID})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Minute)
	defer cancel()

	p := PrepareParams{
		Source: e.S.Source, Version: e.S.Version, Generation: e.S.Generation,
		Target: e.S.Target, Profile: e.S.Profile, ProfileTitle: e.S.ProfileTitle, Snapshot: e.S.Snapshot,
	}
	filename := upstream.ImageBuilderFilename(p.Source, p.Version, p.Target)
	archivePath := CachedArchivePath(filename)

	// 1. 确保压缩包已就绪
	if st, err := os.Stat(archivePath); err != nil || st.Size() == 0 {
		url, err := upstream.ImageBuilderURL(s.Cfg, p.Source, p.Version, p.Target)
		if err != nil {
			s.failPrepare(e, err)
			return
		}
		if err := s.download(ctx, e, url, archivePath, "imagebuilder"); err != nil {
			s.failPrepare(e, err)
			return
		}
	}

	// 2. 校验 sha256（若有 sums）
	s.emit(e, "prepare/progress", prepareProgress{Phase: "verify"})
	if err := s.verifySha256(ctx, p.Source, p.Version, p.Target, filename, archivePath); err != nil {
		s.failPrepare(e, err)
		return
	}

	// 3. CRC32 → 工作目录
	crc, err := CRC32File(archivePath)
	if err != nil {
		s.failPrepare(e, model.ErrInternal("计算压缩包 CRC32 失败：%v", err))
		return
	}
	workDir := WorkDirFor(p.Source, p.Version, p.Profile, crc)
	e.Lock()
	e.S.CRC32 = crc
	e.S.WorkDir = workDir
	e.Unlock()

	// 4. 解压或复用重置
	reused := false
	if _, err := os.Stat(baselinePath(workDir)); err == nil {
		reused = true
	}
	if reused {
		if err := s.ResetWorkspace(e); err != nil {
			s.failPrepare(e, err)
			return
		}
	} else {
		s.emit(e, "prepare/progress", prepareProgress{Phase: "extract"})
		if err := s.extractImageBuilder(archivePath, workDir); err != nil {
			_ = os.RemoveAll(workDir)
			s.failPrepare(e, err)
			return
		}
		if err := s.writeBaselineAndReset(e); err != nil {
			_ = os.RemoveAll(workDir)
			s.failPrepare(e, err)
			return
		}
	}

	// 修复上游压缩包中指向构建容器的失效宿主工具链接（gcc/g++ 等）
	if rerr := repairImageBuilderHostTools(workDir); rerr != nil {
		s.Log.Warn("修复 ImageBuilder 宿主工具链接失败", zap.String("workDir", workDir), zap.Error(rerr))
	}

	// 5. make info
	s.emit(e, "prepare/progress", prepareProgress{Phase: "info"})
	mi, err := s.runMakeInfo(ctx, workDir)
	if err != nil {
		if !reused {
			_ = os.RemoveAll(workDir)
		}
		s.failPrepare(e, err)
		return
	}
	prof, ok := mi.Profiles[p.Profile]
	if !ok {
		s.failPrepare(e, model.NewError(422, "PROFILE_NOT_FOUND", "ImageBuilder 中不存在型号 %s", p.Profile))
		return
	}
	gen := p.Generation
	if gen == "" {
		gen, _ = upstream.GenerationOf(p.Version)
	}
	excl := []string{}
	pkgs := []string{}
	for _, t := range prof.Packages {
		if strings.HasPrefix(t, "-") {
			excl = append(excl, t)
		} else {
			pkgs = append(pkgs, t)
		}
	}
	title := prof.Title
	if title == "" {
		title = p.ProfileTitle
	}

	e.Lock()
	e.S.Generation = gen
	e.S.Snapshot = p.Version == upstream.SnapshotVersion
	e.S.ProfileTitle = title
	e.S.Arch = mi.Architecture
	e.S.Revision = mi.Revision
	e.S.DefaultPackages = nonNil(mi.Default)
	e.S.ProfilePackages = pkgs
	e.S.ProfileExcludes = excl
	e.S.MaxStep = 1
	e.Preparing = false
	e.PrepareError = ""
	e.PrepareCode = ""
	e.WorkspaceReused = reused
	if err := e.Save(); err != nil {
		s.Log.Warn("保存会话失败", zap.Error(err))
	}
	view := e.View()
	e.Unlock()
	s.emit(e, "prepare/done", map[string]any{"session": view, "reset": reused})
	s.Log.Info("会话准备完成", zap.String("sessionId", e.S.ID), zap.String("workDir", workDir), zap.Bool("reused", reused))
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// extractImageBuilder 解压 tar.zst 到 workDir（去掉顶层目录），并校验存在 Makefile。
func (s *Service) extractImageBuilder(archivePath, workDir string) error {
	tmp := workDir + ".extracting"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return model.ErrInternal("创建临时目录失败：%v", err)
	}
	_, err := archive.Extract(archivePath, "tar.zst", tmp, archive.Options{
		MaxEntries: 50000, MaxBytes: 4 << 30, StripFirst: true,
		// 上游 ImageBuilder 自带指向宿主机工具的绝对符号链接（如 /usr/bin/file、/usr/bin/perl）。
		AllowAbsSymlinks: true,
	})
	if err != nil {
		_ = os.RemoveAll(tmp)
		return err
	}
	if _, err := os.Stat(filepath.Join(tmp, "Makefile")); err != nil {
		_ = os.RemoveAll(tmp)
		return model.NewError(422, "INVALID_ARCHIVE", "ImageBuilder 压缩包内容异常：缺少 Makefile")
	}
	_ = os.RemoveAll(workDir)
	if err := os.Rename(tmp, workDir); err != nil {
		_ = os.RemoveAll(tmp)
		return model.ErrInternal("移动解压目录失败：%v", err)
	}
	if rerr := repairImageBuilderHostTools(workDir); rerr != nil {
		s.Log.Warn("修复 ImageBuilder 宿主工具链接失败", zap.String("workDir", workDir), zap.Error(rerr))
	}
	return nil
}

// writeBaselineAndReset 记录 baseline 并初始化会话工作区目录。
func (s *Service) writeBaselineAndReset(e *session.Entry) error {
	workDir := e.S.WorkDir
	repoFile := model.RepositoryFile(e.S.Generation)
	data, err := os.ReadFile(filepath.Join(workDir, repoFile))
	if err != nil {
		return model.ErrInternal("读取 %s 失败：%v", repoFile, err)
	}
	keys, err := listFileNames(filepath.Join(workDir, "keys"))
	if err != nil {
		return model.ErrInternal("读取 keys 目录失败：%v", err)
	}
	pkgs, err := listFileNames(filepath.Join(workDir, "packages"))
	if err != nil {
		return model.ErrInternal("读取 packages 目录失败：%v", err)
	}
	bl := &Baseline{RepoFile: repoFile, RepoContent: string(data), Keys: keys, Packages: pkgs}
	if err := WriteBaseline(workDir, bl); err != nil {
		return model.ErrInternal("写入 baseline 失败：%v", err)
	}
	return s.ResetWorkspace(e)
}

func listFileNames(dir string) ([]string, error) {
	out := []string{}
	ents, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	for _, ent := range ents {
		out = append(out, ent.Name())
	}
	return out, nil
}

// ResetWorkspace 按 baseline 把工作区恢复到初始状态（FR-1.6），并重置会话内的软件源/软件/配置。
func (s *Service) ResetWorkspace(e *session.Entry) error {
	workDir := e.S.WorkDir
	bl, err := ReadBaseline(workDir)
	if err != nil {
		return model.ErrInternal("读取 baseline 失败：%v", err)
	}
	// 仓库文件
	if bl.RepoFile != "" {
		if err := session.WriteFileAtomic(filepath.Join(workDir, bl.RepoFile), []byte(bl.RepoContent), 0o644); err != nil {
			return model.ErrInternal("恢复仓库文件失败：%v", err)
		}
	}
	// keys / packages
	if err := removeNotIn(filepath.Join(workDir, "keys"), bl.Keys); err != nil {
		return model.ErrInternal("清理 keys 失败：%v", err)
	}
	if err := removeNotIn(filepath.Join(workDir, "packages"), bl.Packages); err != nil {
		return model.ErrInternal("清理 packages 失败：%v", err)
	}
	_ = os.MkdirAll(filepath.Join(workDir, "keys"), 0o755)
	_ = os.MkdirAll(filepath.Join(workDir, "packages"), 0o755)
	// files
	if err := clearDirContents(filepath.Join(workDir, "files")); err != nil {
		return model.ErrInternal("清空 files 失败：%v", err)
	}
	_ = os.MkdirAll(filepath.Join(workDir, "files"), 0o755)
	// 临时区与 bin
	_ = os.RemoveAll(filepath.Join(workDir, sessionDirName, "tmp"))
	_ = os.RemoveAll(filepath.Join(workDir, "bin"))
	// 会话状态
	e.Lock()
	e.S.Repositories = model.Repositories{Presets: []string{}, Custom: []model.CustomSource{}}
	e.S.Software = model.Software{Added: []string{}, Removed: []string{}, Custom: []model.CustomPackage{}}
	e.S.Config = model.Config{
		LAN:            model.LANConfig{Enabled: true, IPAddr: "192.168.1.1", Netmask: "255.255.255.0"},
		RootfsPartsize: model.DefaultRootfsPartsize,
	}
	if e.S.MaxStep > 1 {
		e.S.MaxStep = 1
	}
	e.Unlock()
	return nil
}

func removeNotIn(dir string, keep []string) error {
	keepSet := map[string]bool{}
	for _, k := range keep {
		keepSet[k] = true
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, ent := range ents {
		if !keepSet[ent.Name()] {
			_ = os.RemoveAll(filepath.Join(dir, ent.Name()))
		}
	}
	return nil
}

// clearDirContents 清空目录内容但保留目录本身。
func clearDirContents(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, ent := range ents {
		if err := os.RemoveAll(filepath.Join(dir, ent.Name())); err != nil {
			return err
		}
	}
	return nil
}

func tmpDir(workDir string) string {
	return filepath.Join(workDir, sessionDirName, "tmp")
}

// freshTmp 返回清空后的 .wct/tmp 目录。
func freshTmp(workDir string) (string, error) {
	d := tmpDir(workDir)
	if err := os.RemoveAll(d); err != nil {
		return "", err
	}
	if err := os.MkdirAll(d, 0o755); err != nil {
		return "", err
	}
	return d, nil
}

// download 流式下载到 dst，带重试与进度事件（prepare/download 阶段由 prepare=true 控制事件名）。
// 其余上传/调用方使用 downloadWithProgress 自定义回调。
func (s *Service) download(ctx context.Context, e *session.Entry, url, dst string, _ string) error {
	return s.downloadWithProgress(ctx, url, dst, func(rec, total int64) {
		pct := 0
		if total > 0 {
			pct = int(rec * 100 / total)
		}
		s.emit(e, "prepare/progress", prepareProgress{Phase: "download", Received: rec, Total: total, Percent: pct})
	})
}

func (s *Service) downloadWithProgress(ctx context.Context, url, dst string, progress func(rec, total int64)) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return model.ErrInternal("创建下载目录失败：%v", err)
	}
	var lastErr error
	attempts := s.Cfg.Upstream.Retries + 1
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			select {
			case <-time.After(time.Duration(attempt) * time.Second):
			case <-ctx.Done():
				return model.NewError(504, "UPSTREAM_TIMEOUT", "下载超时：%s", url)
			}
		}
		part := dst + ".part"
		_ = os.Remove(part)
		f, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			return model.ErrInternal("创建文件失败：%v", err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			_ = f.Close()
			_ = os.Remove(part)
			return model.ErrBadRequest("非法的下载地址：%s", url)
		}
		req.Header.Set("User-Agent", "WCT/1.0")
		resp, err := s.HTTP.Do(req)
		if err != nil {
			_ = f.Close()
			_ = os.Remove(part)
			lastErr = err
			if ctx.Err() != nil {
				break
			}
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			_ = resp.Body.Close()
			_ = f.Close()
			_ = os.Remove(part)
			if resp.StatusCode == 404 {
				return model.NewError(404, "UPSTREAM_NOT_FOUND", "下载地址不存在：%s", url)
			}
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		total := resp.ContentLength
		buf := make([]byte, 64<<10)
		var received int64
		lastPush := time.Time{}
		var copyErr error
		for {
			n, rerr := resp.Body.Read(buf)
			if n > 0 {
				if _, werr := f.Write(buf[:n]); werr != nil {
					copyErr = werr
					break
				}
				received += int64(n)
				if progress != nil && (time.Since(lastPush) > 200*time.Millisecond) {
					progress(received, total)
					lastPush = time.Now()
				}
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				copyErr = rerr
				break
			}
		}
		_ = resp.Body.Close()
		cerr := f.Close()
		if copyErr != nil || cerr != nil {
			_ = os.Remove(part)
			if copyErr != nil {
				lastErr = copyErr
			} else {
				lastErr = cerr
			}
			if ctx.Err() != nil {
				break
			}
			continue
		}
		if total > 0 && received != total {
			_ = os.Remove(part)
			lastErr = fmt.Errorf("下载不完整：期望 %d 字节，实际 %d 字节", total, received)
			continue
		}
		if progress != nil {
			progress(received, total)
		}
		if err := os.Rename(part, dst); err != nil {
			_ = os.Remove(part)
			return model.ErrInternal("保存下载文件失败：%v", err)
		}
		return nil
	}
	if lastErr == nil {
		lastErr = errors.New("未知错误")
	}
	if errors.Is(lastErr, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return model.NewError(504, "UPSTREAM_TIMEOUT", "下载超时：%s", url)
	}
	return model.NewError(502, "UPSTREAM_ERROR", "下载失败（%s）：%v", url, lastErr)
}

func (s *Service) verifySha256(ctx context.Context, source, version, target, filename, archivePath string) error {
	sumsURL := upstream.Sha256SumsURL(s.Cfg, source, version, target)
	key := source + "/" + version + "/sha256sums-" + strings.ReplaceAll(target, "/", "__")
	text, err := s.Up.FetchText(ctx, sumsURL, key, s.Cfg.Upstream.TTL.Index)
	if err != nil {
		// sha256sums 不可用时跳过校验（CRC 仍保证目录命名一致）。
		s.Log.Warn("未能获取 sha256sums，跳过哈希校验", zap.String("url", sumsURL), zap.Error(err))
		return nil
	}
	want := upstream.Sha256For(text, filename)
	if want == "" {
		return nil
	}
	got, err := sha256File(archivePath)
	if err != nil {
		return model.ErrInternal("计算 sha256 失败：%v", err)
	}
	if !strings.EqualFold(got, want) {
		_ = os.Remove(archivePath)
		return model.NewError(502, "UPSTREAM_ERROR", "ImageBuilder 压缩包 sha256 校验失败，已删除损坏文件，请重试")
	}
	return nil
}
