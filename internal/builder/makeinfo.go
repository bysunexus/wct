package builder

import (
	"regexp"
	"strings"
)

// MakeInfo 是 `make info` 输出的解析结果。
type MakeInfo struct {
	Target       string
	Architecture string
	Revision     string
	Default      []string
	Profiles     map[string]*MakeProfile
}

type MakeProfile struct {
	ID       string
	Title    string
	Packages []string
}

var (
	reQuoted = regexp.MustCompile(`^([A-Za-z ]+):\s*"([^"]*)"\s*$`)
	reDefPkg = regexp.MustCompile(`^Default Packages:\s*(.*)$`)
)

// ParseMakeInfo 解析 `make info` 文本。宽容处理 TMPDIR 警告等噪声行。
func ParseMakeInfo(text string) *MakeInfo {
	mi := &MakeInfo{Profiles: map[string]*MakeProfile{}}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	inProfiles := false
	var cur *MakeProfile
	for _, raw := range lines {
		if !inProfiles {
			trimmed := strings.TrimSpace(raw)
			if m := reQuoted.FindStringSubmatch(trimmed); m != nil {
				switch m[1] {
				case "Current Target":
					mi.Target = m[2]
				case "Current Architecture":
					mi.Architecture = m[2]
				case "Current Revision":
					mi.Revision = m[2]
				}
				continue
			}
			if m := reDefPkg.FindStringSubmatch(trimmed); m != nil {
				mi.Default = splitTokens(m[1])
				continue
			}
			if trimmed == "Available Profiles:" {
				inProfiles = true
			}
			continue
		}
		if strings.TrimSpace(raw) == "" {
			continue
		}
		// profile 块开始：非空白开头且以 ":" 结尾
		if raw[0] != ' ' && raw[0] != '\t' {
			name := strings.TrimSuffix(strings.TrimSpace(raw), ":")
			if strings.HasSuffix(strings.TrimSpace(raw), ":") && name != "" {
				cur = &MakeProfile{ID: name}
				mi.Profiles[name] = cur
			}
			continue
		}
		if cur == nil {
			continue
		}
		line := strings.TrimSpace(raw)
		switch {
		case strings.HasPrefix(line, "Packages:"):
			cur.Packages = append(cur.Packages, splitTokens(strings.TrimPrefix(line, "Packages:"))...)
		case strings.HasPrefix(line, "hasImageMetadata:"):
			continue
		default:
			if cur.Title == "" {
				cur.Title = line
			}
		}
	}
	return mi
}

func splitTokens(s string) []string {
	return strings.Fields(s)
}
