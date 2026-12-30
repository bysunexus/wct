package pkgmgr

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"wct/internal/model"
)

var (
	apkFallbackRe = regexp.MustCompile(`^(.+?)-(\d[^-]*(?:-r\d+)?)\.apk$`)
	ipkFallbackRe = regexp.MustCompile(`^([^_]+)_`)
	controlPkgRe  = regexp.MustCompile(`(?m)^Package:\s*(\S+)\s*$`)
)

// NameFromAPK 优先使用 ImageBuilder 自带 apk adbdump 解析，失败回退文件名。
func NameFromAPK(ctx context.Context, workDir, filePath string) (string, error) {
	apkBin := filepath.Join(workDir, "staging_dir", "host", "bin", "apk")
	if out, err := runAdbdump(ctx, apkBin, filePath); err == nil {
		if n := parseAdbdumpName(out); n != "" {
			return n, nil
		}
	}
	return apkNameFromFilename(filepath.Base(filePath))
}

func runAdbdump(ctx context.Context, apkBin, file string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, apkBin, "adbdump", file)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return stdout.String(), nil
}

// parseAdbdumpName 解析 adbdump YAML 输出中的包名：优先 info: 块下的 name:，否则取首个顶层 name:。
func parseAdbdumpName(out string) string {
	lines := strings.Split(out, "\n")
	infoIndent := -1
	inInfo := false
	for _, raw := range lines {
		if strings.TrimSpace(raw) == "" || strings.HasPrefix(strings.TrimSpace(raw), "#") {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " "))
		line := strings.TrimSpace(raw)
		if inInfo {
			if indent <= infoIndent {
				inInfo = false
			} else if strings.HasPrefix(line, "name:") {
				v := parseYAMLValue(strings.TrimPrefix(line, "name:"))
				if v != "" {
					return v
				}
			}
		}
		if line == "info:" {
			inInfo = true
			infoIndent = indent
		}
	}
	// 兜底：首个 name: 行
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "name:") {
			if v := parseYAMLValue(strings.TrimPrefix(line, "name:")); v != "" {
				return v
			}
		}
	}
	return ""
}

func parseYAMLValue(v string) string {
	v = strings.TrimSpace(v)
	v = strings.Trim(v, `"'`)
	if i := strings.IndexAny(v, " \t#"); i > 0 {
		v = v[:i]
	}
	return v
}

func apkNameFromFilename(base string) (string, error) {
	m := apkFallbackRe.FindStringSubmatch(base)
	if m == nil || m[1] == "" {
		return "", model.NewError(422, "PACKAGE_PARSE_FAILED", "无法从 apk 文件解析包名，请确认文件名为“包名-版本.apk”格式：%s", base)
	}
	return m[1], nil
}

// NameFromIPK 读取 control.tar.gz 内 control 的 Package 字段，失败回退文件名。
func NameFromIPK(filePath string) (string, error) {
	if n, err := ipkNameFromControl(filePath); err == nil && n != "" {
		return n, nil
	}
	base := filepath.Base(filePath)
	m := ipkFallbackRe.FindStringSubmatch(base)
	if m == nil || m[1] == "" {
		return "", model.NewError(422, "PACKAGE_PARSE_FAILED", "无法从 ipk 文件解析包名，请确认文件名为“包名_版本_架构.ipk”格式：%s", base)
	}
	return m[1], nil
}

func ipkNameFromControl(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		name := strings.TrimPrefix(h.Name, "./")
		if name != "control.tar.gz" {
			continue
		}
		inner := io.LimitReader(tr, 16<<20)
		igz, err := gzip.NewReader(inner)
		if err != nil {
			return "", err
		}
		itr := tar.NewReader(igz)
		for {
			ih, err := itr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", err
			}
			if strings.TrimPrefix(ih.Name, "./") == "control" {
				b, err := io.ReadAll(io.LimitReader(itr, 1<<20))
				if err != nil {
					return "", err
				}
				m := controlPkgRe.FindSubmatch(b)
				if m == nil {
					return "", nil
				}
				return string(m[1]), nil
			}
		}
	}
}
