package catalog

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// ParseCommonPackages 解析常用软件列表：每行一个包名，忽略空行与 # 注释行，去重并保持原顺序。
// 非法包名会报错并指出行号，便于用户修正配置文件。
func ParseCommonPackages(r io.Reader) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	sc := bufio.NewScanner(r)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		// 兼容 UTF-8 BOM
		if lineNo == 1 {
			line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !ValidPackageName(line) {
			return nil, fmt.Errorf("常用软件列表第 %d 行包含非法包名: %q", lineNo, line)
		}
		if seen[line] {
			continue
		}
		seen[line] = true
		out = append(out, line)
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("读取常用软件列表失败: %w", err)
	}
	return out, nil
}

// LoadCommonPackages 从文件加载常用软件列表。
func LoadCommonPackages(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ParseCommonPackages(f)
}
