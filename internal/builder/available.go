package builder

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"wct/internal/catalog"
	"wct/internal/model"
	"wct/internal/session"
)

// availableCacheTTL 控制软件源包列表的内存缓存时长；软件源或 key 变化会立即失效。
const availableCacheTTL = 10 * time.Minute

type availableCacheEntry struct {
	key  string
	at   time.Time
	pkgs []catalog.Entry
}

// AvailablePackages 返回当前会话软件源中真实存在的全部软件包。
// 其中 data/packages.json 有记录的包附带 description/type，其余仅返回包名；
// packages.json 中但软件源里不存在的包不会返回。
func (s *Service) AvailablePackages(ctx context.Context, e *session.Entry) ([]catalog.Entry, error) {
	e.Lock()
	workDir := e.S.WorkDir
	gen := e.S.Generation
	arch := e.S.Arch
	e.Unlock()
	if workDir == "" {
		return nil, model.ErrConflict("SESSION_NOT_READY", "会话尚未准备完成，请等待第一步完成")
	}
	repoFile := model.RepositoryFile(gen)
	key, err := availableSourceKey(workDir, repoFile, gen, arch)
	if err != nil {
		return nil, model.ErrInternal("读取软件源配置失败：%v", err)
	}

	s.availMu.Lock()
	if s.avail != nil {
		if c, ok := s.avail[workDir]; ok && c.key == key && time.Since(c.at) < availableCacheTTL {
			out := make([]catalog.Entry, len(c.pkgs))
			copy(out, c.pkgs)
			s.availMu.Unlock()
			return out, nil
		}
	}
	s.availMu.Unlock()

	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	names, err := s.fetchSourcePackageNames(cctx, workDir, gen, arch, repoFile)
	if err != nil {
		return nil, model.NewError(502, "SOURCE_PACKAGES_FAILED", "获取软件源软件列表失败：%v", err)
	}
	out := s.enrichAvailable(names)

	s.availMu.Lock()
	if s.avail == nil {
		s.avail = map[string]availableCacheEntry{}
	}
	s.avail[workDir] = availableCacheEntry{key: key, at: time.Now(), pkgs: out}
	s.availMu.Unlock()

	cp := make([]catalog.Entry, len(out))
	copy(cp, out)
	return cp, nil
}

// enrichAvailable 以软件源包名为准，用 packages.json 补充描述与分类。
func (s *Service) enrichAvailable(names map[string]bool) []catalog.Entry {
	out := make([]catalog.Entry, 0, len(names))
	used := make(map[string]bool, len(names))
	if s.Cat != nil {
		for _, ce := range s.Cat.All() {
			if names[ce.Name] {
				out = append(out, ce)
				used[ce.Name] = true
			}
		}
	}
	rest := make([]string, 0, len(names))
	for n := range names {
		if !used[n] {
			rest = append(rest, n)
		}
	}
	sort.Strings(rest)
	for _, n := range rest {
		out = append(out, catalog.Entry{Name: n})
	}
	return out
}

// availableSourceKey 根据仓库文件与 keys 目录内容生成缓存键。
func availableSourceKey(workDir, repoFile, gen, arch string) (string, error) {
	h := sha256.New()
	repo, err := os.ReadFile(filepath.Join(workDir, repoFile))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	h.Write([]byte(gen + "\x00" + arch + "\x00"))
	h.Write(repo)
	keysDir := filepath.Join(workDir, "keys")
	ents, _ := os.ReadDir(keysDir)
	for _, ent := range ents {
		if ent.IsDir() {
			continue
		}
		b, rerr := os.ReadFile(filepath.Join(keysDir, ent.Name()))
		if rerr != nil {
			continue
		}
		h.Write([]byte("\x00" + ent.Name() + "\x00"))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func (s *Service) fetchSourcePackageNames(ctx context.Context, workDir, gen, arch, repoFile string) (map[string]bool, error) {
	tmp, err := os.MkdirTemp(filepath.Join(workDir, sessionDirName), "avail-")
	if err != nil {
		return nil, fmt.Errorf("创建临时目录失败：%w", err)
	}
	defer os.RemoveAll(tmp)
	if gen == "24.10" {
		return fetchOpkgPackageNames(ctx, workDir, arch, repoFile, tmp)
	}
	return fetchApkPackageNames(ctx, workDir, arch, repoFile, tmp)
}

func limitBytes(b *bytes.Buffer, limit int) {
	if b.Len() > limit {
		trimmed := b.String()[b.Len()-limit:]
		b.Reset()
		b.WriteString(trimmed)
	}
}

func runCapture(ctx context.Context, dir string, env []string, name string, args ...string) (string, error) {
	return runCaptureLimit(ctx, dir, env, 1<<20, name, args...)
}

func runCaptureLimit(ctx context.Context, dir string, env []string, limit int, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	limitBytes(&out, limit)
	return out.String(), err
}

// fetchApkPackageNames 使用 ImageBuilder 自带的 apk 工具拉取仓库索引，再从索引中提取包名。
func fetchApkPackageNames(ctx context.Context, workDir, arch, repoFile, tmp string) (map[string]bool, error) {
	apk := filepath.Join(workDir, "staging_dir", "host", "bin", "apk")
	root := filepath.Join(tmp, "root")
	cache := filepath.Join(tmp, "dl")
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return nil, err
	}

	// 非 root 下 apk-tools 3 需要 --usermode 初始化本地数据库（仅 add/initdb 接受该选项）。
	global := func(extra []string) []string {
		args := append([]string{}, extra...)
		args = append(args,
			"--root", root,
			"--keys-dir", filepath.Join(workDir, "keys"),
			"--no-logfile",
			"--repositories-file", filepath.Join(workDir, repoFile),
			"--cache-dir", cache,
			"--arch", arch,
		)
		return args
	}
	initExtra := []string{}
	if os.Geteuid() != 0 {
		initExtra = append(initExtra, "--usermode")
	}
	initArgs := append(global(initExtra), "add", "--arch", arch, "--initdb")
	_, _ = runCapture(ctx, workDir, nil, apk, initArgs...)

	runUpdate := func(extraGlobal []string) (string, error) {
		_ = os.RemoveAll(cache)
		if err := os.MkdirAll(cache, 0o755); err != nil {
			return "", err
		}
		args := append(global(extraGlobal), "update")
		return runCapture(ctx, workDir, nil, apk, args...)
	}

	out, uerr := runUpdate(nil)
	files, _ := filepath.Glob(filepath.Join(cache, "APKINDEX.*"))
	if len(files) == 0 {
		// 某些自定义源未通过签名校验时，退化为不校验收取可读索引。
		out2, uerr2 := runUpdate([]string{"--allow-untrusted"})
		files, _ = filepath.Glob(filepath.Join(cache, "APKINDEX.*"))
		if len(files) == 0 {
			msg := strings.TrimSpace(out)
			if msg == "" {
				msg = strings.TrimSpace(out2)
			}
			if uerr != nil {
				return nil, fmt.Errorf("apk update 失败：%v %s", uerr, tailString(msg, 300))
			}
			if uerr2 != nil {
				return nil, fmt.Errorf("apk update 失败：%v %s", uerr2, tailString(msg, 300))
			}
			return nil, fmt.Errorf("apk update 后未找到仓库索引")
		}
	}

	names := map[string]bool{}
	for _, f := range files {
		dump, derr := runCaptureLimit(ctx, workDir, nil, 64<<20, apk, "adbdump", f)
		if derr != nil {
			continue
		}
		sc := bufio.NewScanner(strings.NewReader(dump))
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if !strings.HasPrefix(line, "- name: ") {
				continue
			}
			name := strings.TrimSpace(strings.TrimPrefix(line, "- name: "))
			if catalog.ValidPackageName(name) {
				names[name] = true
			}
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("软件源索引中没有可用的软件包")
	}
	return names, nil
}

func mergeEnv(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		if i := strings.IndexByte(kv, '='); i > 0 {
			if _, ok := overrides[kv[:i]]; ok {
				continue
			}
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		out = append(out, k+"="+v)
	}
	return out
}

// fetchOpkgPackageNames 使用 ImageBuilder 自带的 opkg 工具更新软件源列表，并解析列表文件中的包名。
func fetchOpkgPackageNames(ctx context.Context, workDir, arch, repoFile, tmp string) (map[string]bool, error) {
	opkg := filepath.Join(workDir, "staging_dir", "host", "bin", "opkg")
	root := filepath.Join(tmp, "root")
	lists := filepath.Join(tmp, "lists")
	cache := filepath.Join(tmp, "dl")
	if err := os.MkdirAll(filepath.Join(root, "tmp"), 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(lists, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cache, 0o755); err != nil {
		return nil, err
	}
	relLists, err := filepath.Rel(root, lists)
	if err != nil {
		return nil, err
	}
	hostBin := filepath.Join(workDir, "staging_dir", "host", "bin")
	env := mergeEnv(os.Environ(), map[string]string{
		"PATH":           hostBin + ":" + os.Getenv("PATH"),
		"OPKG_KEYS":      filepath.Join(workDir, "keys"),
		"IPKG_NO_SCRIPT": "1",
		"IPKG_INSTROOT":  root,
		"TMPDIR":         filepath.Join(root, "tmp"),
	})
	args := []string{
		"--offline-root", root,
		"--force-postinstall",
		"--add-dest", "root:/",
		"--add-arch", "all:100",
		"--add-arch", arch + ":200",
		"-f", filepath.Join(workDir, repoFile),
		"--verify-program", filepath.Join(workDir, "scripts", "opkg-key"),
		"--cache", cache,
		"--lists-dir", relLists,
		"update",
	}
	out, uerr := runCapture(ctx, workDir, env, opkg, args...)

	ents, lerr := os.ReadDir(lists)
	if lerr != nil {
		return nil, fmt.Errorf("读取 opkg 列表目录失败：%v", lerr)
	}
	names := map[string]bool{}
	for _, ent := range ents {
		if ent.IsDir() || strings.HasSuffix(ent.Name(), ".sig") {
			continue
		}
		f, oerr := os.Open(filepath.Join(lists, ent.Name()))
		if oerr != nil {
			continue
		}
		var r io.Reader = f
		var gz *gzip.Reader
		magic := make([]byte, 2)
		if n, _ := io.ReadFull(f, magic); n == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
			if _, serr := f.Seek(0, io.SeekStart); serr == nil {
				if g, gerr := gzip.NewReader(f); gerr == nil {
					gz = g
					r = gz
				}
			}
		} else {
			_, _ = f.Seek(0, io.SeekStart)
		}
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if !strings.HasPrefix(line, "Package:") {
				continue
			}
			name := strings.TrimSpace(strings.TrimPrefix(line, "Package:"))
			if catalog.ValidPackageName(name) {
				names[name] = true
			}
		}
		if gz != nil {
			_ = gz.Close()
		}
		_ = f.Close()
	}
	if len(names) == 0 {
		msg := strings.TrimSpace(out)
		if uerr != nil {
			return nil, fmt.Errorf("opkg update 失败：%v %s", uerr, tailString(msg, 300))
		}
		return nil, fmt.Errorf("软件源索引中没有可用的软件包")
	}
	return names, nil
}
