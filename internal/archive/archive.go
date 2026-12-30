package archive

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/ulikunitz/xz"

	"wct/internal/model"
)

type Options struct {
	MaxEntries int
	MaxBytes   int64
	StripFirst bool // 去掉首个路径分量（ImageBuilder 顶层目录）
	// AllowAbsSymlinks 允许指向绝对路径的符号链接。
	// 仅用于 ImageBuilder 压缩包：上游产物中的 host 工具链接（如 file -> /usr/bin/file）就是绝对链接；
	// 用户上传的配置包默认拒绝。
	AllowAbsSymlinks bool
	// SkipUnsafeSymlinks 遇到指向绝对路径或越界的符号链接时不报错，直接跳过（不创建该链接）。
	// 用于用户上传的配置包：路由器备份包中常见 etc/collectd.conf -> /var/etc/collectd.conf 这类链接。
	SkipUnsafeSymlinks bool
}

type Entry struct {
	Path string // 相对目标目录的路径（已 strip）
	Size int64
	Mode string
	Type string // file | dir | symlink
}

// DetectKind 按文件名识别压缩格式。
func DetectKind(name string) (string, bool) {
	l := strings.ToLower(name)
	switch {
	case strings.HasSuffix(l, ".tar.zst"):
		return "tar.zst", true
	case strings.HasSuffix(l, ".tar.xz"):
		return "tar.xz", true
	case strings.HasSuffix(l, ".tar.bz2"):
		return "tar.bz2", true
	case strings.HasSuffix(l, ".tar.gz"), strings.HasSuffix(l, ".tgz"):
		return "tar.gz", true
	case strings.HasSuffix(l, ".tar"):
		return "tar", true
	case strings.HasSuffix(l, ".zip"):
		return "zip", true
	}
	return "", false
}

// CleanRel 规范化归档内路径，拒绝绝对路径与 .. 穿越。
func CleanRel(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" {
		return "", errors.New("空路径")
	}
	if strings.HasPrefix(name, "/") {
		return "", fmt.Errorf("归档包含绝对路径：%s", name)
	}
	// 逐段检查（在 Clean 之前，否则 "a/../b" 会被静默规范化）。
	for _, seg := range strings.Split(name, "/") {
		if seg == ".." {
			return "", fmt.Errorf("归档包含路径穿越：%s", name)
		}
	}
	clean := path.Clean(name)
	if clean == "." {
		return "", nil
	}
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("归档包含路径穿越：%s", name)
	}
	return clean, nil
}

func stripFirstComponent(p string) string {
	i := strings.IndexByte(p, '/')
	if i < 0 {
		return ""
	}
	return p[i+1:]
}

// safeJoin 保证结果在 root 内。
func safeJoin(root, rel string) (string, error) {
	full := filepath.Join(root, filepath.FromSlash(rel))
	cleanRoot := filepath.Clean(root)
	if full != cleanRoot && !strings.HasPrefix(full, cleanRoot+string(filepath.Separator)) {
		return "", fmt.Errorf("路径越界：%s", rel)
	}
	return full, nil
}

// Extract 安全解压。失败时调用方负责清理 dest。
func Extract(archivePath, kind, dest string, opt Options) ([]Entry, error) {
	if opt.MaxEntries <= 0 {
		opt.MaxEntries = 50000
	}
	if opt.MaxBytes <= 0 {
		opt.MaxBytes = 4 << 30
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return nil, model.ErrInternal("创建解压目录失败：%v", err)
	}
	switch kind {
	case "zip":
		return extractZip(archivePath, dest, opt)
	case "tar", "tar.gz", "tgz", "tar.bz2", "tar.xz", "tar.zst":
		return extractTar(archivePath, kind, dest, opt)
	}
	return nil, model.NewError(422, "INVALID_ARCHIVE", "不支持的压缩格式")
}

type dirModTime struct {
	path string
	mod  time.Time
}

func extractTar(archivePath, kind, dest string, opt Options) ([]Entry, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return nil, model.ErrInternal("打开压缩包失败：%v", err)
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, 64<<10)
	var r io.Reader = br
	switch kind {
	case "tar.gz", "tgz":
		gz, err := gzip.NewReader(br)
		if err != nil {
			return nil, model.NewError(422, "INVALID_ARCHIVE", "不是有效的 gzip 压缩包")
		}
		defer gz.Close()
		r = gz
	case "tar.bz2":
		r = bzip2.NewReader(br)
	case "tar.xz":
		xr, err := xz.NewReader(br)
		if err != nil {
			return nil, model.NewError(422, "INVALID_ARCHIVE", "不是有效的 xz 压缩包")
		}
		r = xr
	case "tar.zst":
		zr, err := zstd.NewReader(br)
		if err != nil {
			return nil, model.NewError(422, "INVALID_ARCHIVE", "不是有效的 zstd 压缩包")
		}
		defer zr.Close()
		r = zr
	}
	tr := tar.NewReader(r)
	entries := []Entry{}
	dirs := []dirModTime{}
	var total int64
	seen := map[string]bool{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, model.NewError(422, "INVALID_ARCHIVE", "读取压缩包失败：%s", friendlyArchiveErr(err))
		}
		if len(entries)+1 > opt.MaxEntries {
			return nil, model.NewError(422, "ARCHIVE_TOO_LARGE", "压缩包条目数超过限制（%d）", opt.MaxEntries)
		}
		rel, err := CleanRel(hdr.Name)
		if err != nil {
			return nil, model.NewError(422, "INVALID_ARCHIVE", "%s", err.Error())
		}
		if opt.StripFirst {
			rel = stripFirstComponent(rel)
		}
		if rel == "" {
			continue
		}
		full, err := safeJoin(dest, rel)
		if err != nil {
			return nil, model.NewError(422, "INVALID_ARCHIVE", "%s", err.Error())
		}
		if err := checkNoSymlinkParents(dest, rel); err != nil {
			return nil, err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if fi, lerr := os.Lstat(full); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
				_ = os.Remove(full)
			}
			if err := os.MkdirAll(full, os.FileMode(hdr.Mode)&0o777|0o700); err != nil {
				return nil, model.ErrInternal("创建目录失败：%v", err)
			}
			dirs = append(dirs, dirModTime{path: full, mod: hdr.ModTime})
			entries = append(entries, Entry{Path: rel, Size: 0, Mode: modeStr(hdr.Mode), Type: "dir"})
		case tar.TypeReg, tar.TypeRegA:
			if fi, lerr := os.Lstat(full); lerr == nil {
				if fi.IsDir() {
					return nil, model.NewError(422, "INVALID_ARCHIVE", "归档条目与已有目录冲突：%s", rel)
				}
				// 覆盖同名文件：先移除旧内容（可能是符号链接等），绝不通过旧链接写盘。
				if fi.Mode()&os.ModeSymlink != 0 || seen[rel] {
					_ = os.RemoveAll(full)
				}
			}
			seen[rel] = true
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				return nil, model.ErrInternal("创建目录失败：%v", err)
			}
			if hdr.Size > 0 && total+hdr.Size > opt.MaxBytes {
				return nil, model.NewError(422, "ARCHIVE_TOO_LARGE", "解压后总大小超过限制")
			}
			if err := writeFileLimited(full, tr, hdr.Size, hdr.Mode, opt.MaxBytes-total); err != nil {
				return nil, err
			}
			setModTime(full, hdr.ModTime)
			total += hdr.Size
			entries = append(entries, Entry{Path: rel, Size: hdr.Size, Mode: modeStr(hdr.Mode), Type: "file"})
		case tar.TypeSymlink:
			created, err := writeSymlink(dest, rel, full, hdr.Linkname, opt.AllowAbsSymlinks, opt.SkipUnsafeSymlinks)
			if err != nil {
				return nil, err
			}
			if created {
				entries = append(entries, Entry{Path: rel, Size: 0, Mode: modeStr(hdr.Mode), Type: "symlink"})
			}
		case tar.TypeXGlobalHeader, tar.TypeXHeader:
			continue
		case tar.TypeLink:
			return nil, model.NewError(422, "INVALID_ARCHIVE", "压缩包包含硬链接，已拒绝：%s", rel)
		default:
			if hdr.Typeflag == 0 {
				continue
			}
			return nil, model.NewError(422, "INVALID_ARCHIVE", "压缩包包含不支持的条目类型（%c）：%s", hdr.Typeflag, rel)
		}
	}
	applyDirModTimes(dirs)
	return entries, nil
}

func extractZip(archivePath, dest string, opt Options) ([]Entry, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, model.NewError(422, "INVALID_ARCHIVE", "不是有效的 zip 压缩包")
	}
	defer zr.Close()
	entries := []Entry{}
	dirs := []dirModTime{}
	var total int64
	for i := range zr.File {
		f := zr.File[i]
		if len(entries)+1 > opt.MaxEntries {
			return nil, model.NewError(422, "ARCHIVE_TOO_LARGE", "压缩包条目数超过限制（%d）", opt.MaxEntries)
		}
		rel, err := CleanRel(f.Name)
		if err != nil {
			return nil, model.NewError(422, "INVALID_ARCHIVE", "%s", err.Error())
		}
		if opt.StripFirst {
			rel = stripFirstComponent(rel)
		}
		if rel == "" {
			continue
		}
		full, err := safeJoin(dest, rel)
		if err != nil {
			return nil, model.NewError(422, "INVALID_ARCHIVE", "%s", err.Error())
		}
		if err := checkNoSymlinkParents(dest, rel); err != nil {
			return nil, err
		}
		mode := f.Mode()
		switch {
		case f.FileInfo().IsDir() || strings.HasSuffix(f.Name, "/"):
			if fi, lerr := os.Lstat(full); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
				_ = os.Remove(full)
			}
			if err := os.MkdirAll(full, mode.Perm()|0o700); err != nil {
				return nil, model.ErrInternal("创建目录失败：%v", err)
			}
			dirs = append(dirs, dirModTime{path: full, mod: f.Modified})
			entries = append(entries, Entry{Path: rel, Size: 0, Mode: modeStr(int64(mode.Perm())), Type: "dir"})
		case mode&os.ModeSymlink != 0:
			rc, err := f.Open()
			if err != nil {
				return nil, model.NewError(422, "INVALID_ARCHIVE", "读取压缩包失败：%v", err)
			}
			b, _ := io.ReadAll(io.LimitReader(rc, 4096))
			_ = rc.Close()
			created, err := writeSymlink(dest, rel, full, string(b), opt.AllowAbsSymlinks, opt.SkipUnsafeSymlinks)
			if err != nil {
				return nil, err
			}
			if created {
				entries = append(entries, Entry{Path: rel, Size: 0, Mode: modeStr(int64(mode.Perm())), Type: "symlink"})
			}
		default:
			if f.UncompressedSize64 > uint64(opt.MaxBytes) || total+int64(f.UncompressedSize64) > opt.MaxBytes && f.UncompressedSize64 < 1<<62 {
				return nil, model.NewError(422, "ARCHIVE_TOO_LARGE", "解压后总大小超过限制")
			}
			if fi, lerr := os.Lstat(full); lerr == nil {
				if fi.IsDir() {
					return nil, model.NewError(422, "INVALID_ARCHIVE", "归档条目与已有目录冲突：%s", rel)
				}
				if fi.Mode()&os.ModeSymlink != 0 {
					_ = os.Remove(full)
				}
			}
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				return nil, model.ErrInternal("创建目录失败：%v", err)
			}
			rc, err := f.Open()
			if err != nil {
				return nil, model.NewError(422, "INVALID_ARCHIVE", "读取压缩包失败：%v", err)
			}
			n, werr := writeFileFromReader(full, rc, mode.Perm(), opt.MaxBytes-total)
			_ = rc.Close()
			if werr != nil {
				return nil, werr
			}
			setModTime(full, f.Modified)
			total += n
			entries = append(entries, Entry{Path: rel, Size: n, Mode: modeStr(int64(mode.Perm())), Type: "file"})
		}
	}
	applyDirModTimes(dirs)
	return entries, nil
}

// setModTime 按归档时间恢复文件 mtime。OpenWrt ImageBuilder 的 Makefile 依赖 mtime 判断
// 预置 host 工具是否需要重建；不保留时间会导致 make 误判并重新编译预置工具。
func setModTime(path string, t time.Time) {
	if t.IsZero() {
		return
	}
	_ = os.Chtimes(path, t, t)
}

// applyDirModTimes 在目录内容全部写完后逆序恢复目录 mtime（避免后续写入子项改写目录时间）。
func applyDirModTimes(dirs []dirModTime) {
	for i := len(dirs) - 1; i >= 0; i-- {
		setModTime(dirs[i].path, dirs[i].mod)
	}
}

func writeFileLimited(full string, r io.Reader, size int64, mode int64, remaining int64) error {
	if size > remaining {
		return model.NewError(422, "ARCHIVE_TOO_LARGE", "解压后总大小超过限制")
	}
	perm := os.FileMode(mode)&0o777 | 0o600
	f, err := os.OpenFile(full, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
	if err != nil {
		return model.ErrInternal("写入文件失败：%v", err)
	}
	n, cerr := io.CopyN(f, r, size)
	_ = f.Close()
	if cerr != nil && !errors.Is(cerr, io.EOF) {
		return model.NewError(422, "INVALID_ARCHIVE", "解压文件失败：%v", cerr)
	}
	if n != size {
		return model.NewError(422, "INVALID_ARCHIVE", "压缩包内容不完整")
	}
	_ = os.Chmod(full, perm&0o777)
	return nil
}

func writeFileFromReader(full string, r io.Reader, perm os.FileMode, remaining int64) (int64, error) {
	if perm == 0 {
		perm = 0o644
	}
	f, err := os.OpenFile(full, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm|0o600)
	if err != nil {
		return 0, model.ErrInternal("写入文件失败：%v", err)
	}
	lr := &io.LimitedReader{R: r, N: remaining + 1}
	n, cerr := io.Copy(f, lr)
	_ = f.Close()
	if cerr != nil {
		return n, model.NewError(422, "INVALID_ARCHIVE", "解压文件失败：%v", cerr)
	}
	if n > remaining {
		return n, model.NewError(422, "ARCHIVE_TOO_LARGE", "解压后总大小超过限制")
	}
	_ = os.Chmod(full, perm&0o777)
	return n, nil
}

// checkNoSymlinkParents 确保 rel 的各级父目录都不是符号链接，
// 防止后续条目经由先前创建的符号链接写到解压目录之外。
func checkNoSymlinkParents(root, rel string) error {
	parts := strings.Split(rel, "/")
	cur := filepath.FromSlash(root)
	for _, seg := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, seg)
		fi, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return model.ErrInternal("检查路径失败：%v", err)
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return model.NewError(422, "INVALID_ARCHIVE", "压缩包尝试通过符号链接写入：%s", rel)
		}
		if !fi.IsDir() {
			return model.NewError(422, "INVALID_ARCHIVE", "归档条目与已有文件冲突：%s", rel)
		}
	}
	return nil
}

// writeSymlink 默认仅允许相对且解析后仍位于 dest 内的符号链接；
// allowAbs 为真时（仅 ImageBuilder）允许绝对目标，但绝不允许覆盖已有目录。
// skipUnsafe 为真时（用户配置包），绝对目标或越界目标的符号链接直接跳过（返回 created=false, err=nil），
// 不写入磁盘；其余情况仍按错误处理。
func writeSymlink(root, rel, full, target string, allowAbs, skipUnsafe bool) (bool, error) {
	if target == "" {
		return false, model.NewError(422, "INVALID_ARCHIVE", "符号链接缺少目标：%s", rel)
	}
	t := strings.ReplaceAll(target, "\\", "/")
	if strings.HasPrefix(t, "/") {
		if !allowAbs {
			if skipUnsafe {
				return false, nil
			}
			return false, model.NewError(422, "INVALID_ARCHIVE", "压缩包包含指向绝对路径的符号链接：%s", rel)
		}
	} else {
		// 以链接所在目录为基准解析目标，结果必须仍在 root 内。
		base := path.Dir(rel)
		resolved := path.Clean(path.Join(base, t))
		if resolved == ".." || strings.HasPrefix(resolved, "../") || resolved == "." {
			if skipUnsafe {
				return false, nil
			}
			return false, model.NewError(422, "INVALID_ARCHIVE", "压缩包包含越界的符号链接：%s", rel)
		}
	}
	// 如果目标已存在（或为旧的符号链接/文件），先移除，避免通过旧链接写到 root 外。
	if fi, err := os.Lstat(full); err == nil {
		if fi.IsDir() {
			return false, model.NewError(422, "INVALID_ARCHIVE", "符号链接与已有目录冲突：%s", rel)
		}
		_ = os.Remove(full)
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return false, model.ErrInternal("创建目录失败：%v", err)
	}
	if err := os.Symlink(t, full); err != nil {
		return false, model.ErrInternal("创建符号链接失败：%v", err)
	}
	return true, nil
}

func modeStr(m int64) string {
	return fmt.Sprintf("%04o", m&0o7777)
}

func friendlyArchiveErr(err error) string {
	s := err.Error()
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}
