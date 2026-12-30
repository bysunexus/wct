package catalog

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"

	"wct/internal/model"
)

// PackageNameRe 软件包名规则（FR-3.4/FR-3.5）。
var PackageNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+~-]*$`)

// FileNameRe 上传包文件名规则。
var FileNameRe = PackageNameRe

type Entry struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
}

type rawEntry struct {
	Description string `json:"description"`
	Type        string `json:"type"`
}

type Catalog struct {
	mu      sync.RWMutex
	path    string
	entries []Entry
}

// New 加载并校验软件目录 JSON。校验失败返回错误，调用方可决定是否退出。
func New(path string) (*Catalog, error) {
	c := &Catalog{path: path}
	if err := c.Reload(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Catalog) Reload() error {
	b, err := os.ReadFile(c.path)
	if err != nil {
		return fmt.Errorf("读取软件目录 %s 失败: %w", c.path, err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entries, err := Parse(b)
	if err != nil {
		return err
	}
	c.entries = entries
	return nil
}

// Parse 解析 {"pkg": {"description": "...", "type": "..."}} 并校验。
func Parse(b []byte) ([]Entry, error) {
	var raw map[string]rawEntry
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, fmt.Errorf("软件目录不是合法 JSON: %w", err)
	}
	entries := make([]Entry, 0, len(raw))
	seen := map[string]bool{}
	for name, e := range raw {
		if !PackageNameRe.MatchString(name) {
			return nil, fmt.Errorf("软件目录包含非法包名: %q", name)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return nil, fmt.Errorf("软件目录包含重复包名（忽略大小写）: %s", name)
		}
		seen[key] = true
		if strings.TrimSpace(e.Description) == "" {
			return nil, fmt.Errorf("软件 %s 缺少 description（必填）", name)
		}
		entries = append(entries, Entry{Name: name, Description: strings.TrimSpace(e.Description), Type: strings.TrimSpace(e.Type)})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	return entries, nil
}

func (c *Catalog) All() []Entry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]Entry, len(c.entries))
	copy(out, c.entries)
	return out
}

func (c *Catalog) Has(name string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, e := range c.entries {
		if e.Name == name {
			return true
		}
	}
	return false
}

// Filter 按名称/描述/类型过滤，大小写不敏感。
func (c *Catalog) Filter(q string) []Entry {
	all := c.All()
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return all
	}
	out := make([]Entry, 0, 16)
	for _, e := range all {
		if strings.Contains(strings.ToLower(e.Name), q) ||
			strings.Contains(strings.ToLower(e.Description), q) ||
			strings.Contains(strings.ToLower(e.Type), q) {
			out = append(out, e)
		}
	}
	return out
}

// ValidPackageName 校验软件包名。
func ValidPackageName(name string) bool {
	return len(name) <= 128 && PackageNameRe.MatchString(name)
}

// ValidSourceName 校验发行版名。
func ValidSourceName(s string) bool {
	return s == "openwrt" || s == "immortalwrt"
}

// ErrUnsupported 用于 API 层统一错误。
var _ = model.ErrBadRequest
