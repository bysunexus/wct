package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.uber.org/zap"

	"wct/internal/config"
	"wct/internal/model"
)

const SnapshotVersion = "SNAPSHOT"

// SnapshotGeneration 快照构建使用当前稳定代际（25.12，apk）。
const SnapshotGeneration = "25.12"

type Client struct {
	cfg   *config.Config
	log   *zap.Logger
	http  *http.Client
	cache string
}

func New(cfg *config.Config, log *zap.Logger) *Client {
	return &Client{
		cfg:   cfg,
		log:   log,
		http:  &http.Client{Timeout: cfg.Upstream.Timeout},
		cache: filepath.Join(config.CacheDir, "meta"),
	}
}

// ---------- semver ----------

var semverRe = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

type Semver struct{ Major, Minor, Patch int }

func ParseSemver(v string) (Semver, bool) {
	m := semverRe.FindStringSubmatch(v)
	if m == nil {
		return Semver{}, false
	}
	a, _ := strconv.Atoi(m[1])
	b, _ := strconv.Atoi(m[2])
	c, _ := strconv.Atoi(m[3])
	return Semver{a, b, c}, true
}

func (a Semver) Compare(b Semver) int {
	if a.Major != b.Major {
		return sign(a.Major - b.Major)
	}
	if a.Minor != b.Minor {
		return sign(a.Minor - b.Minor)
	}
	return sign(a.Patch - b.Patch)
}

func sign(x int) int {
	if x < 0 {
		return -1
	}
	if x > 0 {
		return 1
	}
	return 0
}

// AllowedGenerations 仅支持 24.10 / 25.12（不含 23.05）。
var AllowedGenerations = []string{"25.12", "24.10"}

func GenerationOf(version string) (string, bool) {
	if version == SnapshotVersion {
		return SnapshotGeneration, true
	}
	sv, ok := ParseSemver(version)
	if !ok {
		return "", false
	}
	gen := fmt.Sprintf("%d.%d", sv.Major, sv.Minor)
	for _, g := range AllowedGenerations {
		if g == gen {
			return gen, true
		}
	}
	return "", false
}

// FilterVersions 过滤、排序并标注 latest/oldstable。导出便于单测。
func FilterVersions(vl []string, stable, oldstable string) []model.VersionInfo {
	type item struct {
		v  string
		sv Semver
	}
	items := []item{}
	seen := map[string]bool{}
	for _, v := range vl {
		v = strings.TrimSpace(v)
		if seen[v] {
			continue
		}
		if _, ok := GenerationOf(v); !ok || v == SnapshotVersion {
			continue
		}
		sv, _ := ParseSemver(v)
		seen[v] = true
		items = append(items, item{v, sv})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].sv.Compare(items[j].sv) > 0 })
	out := []model.VersionInfo{{
		Version:        SnapshotVersion,
		Generation:     SnapshotGeneration,
		PackageManager: "apk",
		Snapshot:       true,
	}}
	for _, it := range items {
		gen, _ := GenerationOf(it.v)
		pm := "apk"
		if gen == "24.10" {
			pm = "ipk"
		}
		out = append(out, model.VersionInfo{
			Version:        it.v,
			Generation:     gen,
			PackageManager: pm,
			Latest:         it.v == stable,
			OldStable:      it.v == oldstable,
		})
	}
	return out
}

// ---------- 缓存 ----------

func (c *Client) cachePaths(key string) (string, string) {
	dir := filepath.Join(c.cache, key)
	return filepath.Join(dir, "body"), filepath.Join(dir, "time")
}

func (c *Client) readCache(key string, ttl time.Duration) (body []byte, fresh bool, ok bool) {
	bf, tf := c.cachePaths(key)
	b, err := os.ReadFile(bf)
	if err != nil {
		return nil, false, false
	}
	st, err := os.ReadFile(tf)
	if err != nil {
		return nil, false, false
	}
	t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(st)))
	if err != nil {
		return nil, false, false
	}
	return b, time.Since(t) < ttl, true
}

func (c *Client) writeCache(key string, body []byte) {
	bf, tf := c.cachePaths(key)
	dir := filepath.Dir(bf)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		c.log.Warn("写入元数据缓存失败", zap.String("key", key), zap.Error(err))
		return
	}
	tmp := bf + ".tmp"
	if err := os.WriteFile(tmp, body, 0o644); err != nil {
		c.log.Warn("写入元数据缓存失败", zap.String("key", key), zap.Error(err))
		return
	}
	_ = os.Rename(tmp, bf)
	_ = os.WriteFile(tf, []byte(time.Now().UTC().Format(time.RFC3339)), 0o644)
}

// getJSON 带 TTL 缓存与过期降级。key 形如 "openwrt/25.12.7/versions"。
func (c *Client) getJSON(ctx context.Context, url, key string, ttl time.Duration, out any) error {
	if body, fresh, ok := c.readCache(key, ttl); ok {
		if fresh {
			if err := json.Unmarshal(body, out); err == nil {
				return nil
			}
		}
	}
	body, err := c.fetch(ctx, url)
	if err != nil {
		if b, _, ok := c.readCache(key, ttl); ok {
			c.log.Warn("上游拉取失败，降级使用过期缓存", zap.String("url", url), zap.Error(err))
			if jerr := json.Unmarshal(b, out); jerr == nil {
				return nil
			}
		}
		return err
	}
	c.writeCache(key, body)
	if err := json.Unmarshal(body, out); err != nil {
		return model.NewError(502, "UPSTREAM_ERROR", "上游返回的数据无法解析：%s", url)
	}
	return nil
}

func (c *Client) fetch(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Upstream.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
			case <-ctx.Done():
				return nil, model.NewError(504, "UPSTREAM_TIMEOUT", "请求上游超时：%s", url)
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, model.ErrBadRequest("非法的上游地址：%s", url)
		}
		req.Header.Set("User-Agent", "WCT/1.0")
		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = err
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
				continue
			}
			continue
		}
		b, rerr := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		_ = resp.Body.Close()
		if rerr != nil {
			lastErr = rerr
			continue
		}
		if resp.StatusCode == 404 {
			return nil, model.NewError(404, "UPSTREAM_NOT_FOUND", "上游资源不存在：%s", url)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		return b, nil
	}
	if errors.Is(lastErr, context.DeadlineExceeded) {
		return nil, model.NewError(504, "UPSTREAM_TIMEOUT", "请求上游超时：%s", url)
	}
	return nil, model.NewError(502, "UPSTREAM_ERROR", "无法访问上游（%s）：%v", url, lastErr)
}

// ---------- 版本 ----------

type versionsJSON struct {
	Stable    string   `json:"stable_version"`
	OldStable string   `json:"oldstable_version"`
	Versions  []string `json:"versions_list"`
}

func (c *Client) base(source string) (string, error) {
	b, ok := config.BaseURL(c.cfg, source)
	if !ok {
		return "", model.ErrNotFound("SOURCE_NOT_FOUND", "未知发行版：%s", source)
	}
	return b, nil
}

func (c *Client) Versions(ctx context.Context, source string) (*model.VersionsResponse, error) {
	base, err := c.base(source)
	if err != nil {
		return nil, err
	}
	var raw versionsJSON
	url := base + "/.versions.json"
	if err := c.getJSON(ctx, url, source+"/versions", c.cfg.Upstream.TTL.Versions, &raw); err != nil {
		return nil, err
	}
	resp := &model.VersionsResponse{
		Source:    source,
		Name:      sourceName(source),
		Latest:    raw.Stable,
		OldStable: raw.OldStable,
		Versions:  FilterVersions(raw.Versions, raw.Stable, raw.OldStable),
	}
	return resp, nil
}

func sourceName(source string) string {
	switch source {
	case "openwrt":
		return "OpenWrt"
	case "immortalwrt":
		return "ImmortalWrt"
	}
	return source
}

// ValidateVersion 校验版本合法且在当前发行版版本列表中。
func (c *Client) ValidateVersion(ctx context.Context, source, version string) (string, error) {
	gen, ok := GenerationOf(version)
	if !ok {
		return "", model.ErrBadRequest("不支持的版本：%s（仅支持 24.10、25.12 与 SNAPSHOT）", version)
	}
	vs, err := c.Versions(ctx, source)
	if err != nil {
		return "", err
	}
	for _, v := range vs.Versions {
		if v.Version == version {
			return gen, nil
		}
	}
	return "", model.ErrBadRequest("发行版 %s 中不存在版本 %s", source, version)
}

// ---------- 型号 ----------

type overviewJSON struct {
	Profiles []struct {
		ID     string `json:"id"`
		Titles []struct {
			Vendor string `json:"vendor"`
			Model  string `json:"model"`
		} `json:"titles"`
		Target string `json:"target"`
	} `json:"profiles"`
}

func overviewURL(base, version string) string {
	if version == SnapshotVersion {
		return base + "/snapshots/.overview.json"
	}
	return base + "/releases/" + version + "/.overview.json"
}

func targetBase(base, version, target string) string {
	if version == SnapshotVersion {
		return base + "/snapshots/targets/" + target
	}
	return base + "/releases/" + version + "/targets/" + target
}

func titleOf(titles []struct {
	Vendor string `json:"vendor"`
	Model  string `json:"model"`
}) (vendor, title string) {
	parts := []string{}
	for _, t := range titles {
		v := strings.TrimSpace(t.Vendor + " " + t.Model)
		if v != "" {
			parts = append(parts, v)
		}
	}
	if len(parts) == 0 {
		return "", ""
	}
	return titles[0].Vendor, strings.Join(parts, " / ")
}

func Models(ctx context.Context, c *Client, source, version string) (*model.ProfilesResponse, error) {
	base, err := c.base(source)
	if err != nil {
		return nil, err
	}
	var raw overviewJSON
	key := source + "/" + version + "/overview"
	if err := c.getJSON(ctx, overviewURL(base, version), key, c.cfg.Upstream.TTL.Overview, &raw); err != nil {
		return nil, err
	}
	resp := &model.ProfilesResponse{Source: source, Version: version, Models: make([]model.ModelItem, 0, len(raw.Profiles))}
	for _, p := range raw.Profiles {
		if p.Target == "" || p.ID == "" {
			continue
		}
		vendor, title := titleOf(p.Titles)
		resp.Models = append(resp.Models, model.ModelItem{
			Source: source, Version: version, Target: p.Target, ID: p.ID, Title: title, Vendor: vendor, Model: title,
		})
	}
	resp.Count = len(resp.Models)
	return resp, nil
}

type profilesJSON struct {
	Target          string              `json:"target"`
	ArchPackages    string              `json:"arch_packages"`
	DefaultPackages []string            `json:"default_packages"`
	VersionNumber   string              `json:"version_number"`
	Profiles        map[string]profileJ `json:"profiles"`
}

type profileJ struct {
	Titles []struct {
		Vendor string `json:"vendor"`
		Model  string `json:"model"`
	} `json:"titles"`
	DevicePackages []string `json:"device_packages"`
	ArchPackages   string   `json:"arch_packages"`
}

func (c *Client) loadProfiles(ctx context.Context, source, version, target string) (*profilesJSON, error) {
	base, err := c.base(source)
	if err != nil {
		return nil, err
	}
	if target == "" || strings.Contains(target, "..") || strings.HasPrefix(target, "/") {
		return nil, model.ErrBadRequest("非法的 target：%s", target)
	}
	var raw profilesJSON
	// 缓存 key 中 target 含 "/"，替换为 "__" 避免嵌套歧义（仍安全，target 已校验）。
	safeTarget := strings.ReplaceAll(target, "/", "__")
	key := source + "/" + version + "/profiles-" + safeTarget
	url := targetBase(base, version, target) + "/profiles.json"
	if err := c.getJSON(ctx, url, key, c.cfg.Upstream.TTL.Profiles, &raw); err != nil {
		return nil, err
	}
	return &raw, nil
}

// ProfileIDs 返回某 target 下的 profile id 集合（用于校验）。
func (c *Client) ProfileDetail(ctx context.Context, source, version, target, id string) (*model.ProfileDetail, error) {
	raw, err := c.loadProfiles(ctx, source, version, target)
	if err != nil {
		return nil, err
	}
	p, ok := raw.Profiles[id]
	if !ok {
		return nil, model.ErrNotFound("PROFILE_NOT_FOUND", "target %s 下不存在型号 %s", target, id)
	}
	gen, _ := GenerationOf(version)
	arch := p.ArchPackages
	if arch == "" {
		arch = raw.ArchPackages
	}
	_, title := titleOf(p.Titles)
	devPkgs := []string{}
	for _, d := range p.DevicePackages {
		if strings.HasPrefix(d, "-") {
			continue
		}
		devPkgs = append(devPkgs, d)
	}
	excl := []string{}
	for _, d := range p.DevicePackages {
		if strings.HasPrefix(d, "-") {
			excl = append(excl, d)
		}
	}
	_ = excl
	if title == "" {
		title = id
	}
	filename := ImageBuilderFilename(source, version, target)
	return &model.ProfileDetail{
		Source:          source,
		Version:         version,
		Target:          target,
		ID:              id,
		Title:           title,
		Arch:            arch,
		Generation:      gen,
		DefaultPackages: nonNil(raw.DefaultPackages),
		DevicePackages:  devPkgs,
		ImageBuilder:    filename,
		Snapshot:        version == SnapshotVersion,
	}, nil
}

// ImageBuilderFilename 推导 imagebuilder 压缩包文件名。
func ImageBuilderFilename(source, version, target string) string {
	t := strings.ReplaceAll(target, "/", "-")
	if version == SnapshotVersion {
		return fmt.Sprintf("%s-imagebuilder-%s.Linux-x86_64.tar.zst", source, t)
	}
	return fmt.Sprintf("%s-imagebuilder-%s-%s.Linux-x86_64.tar.zst", source, version, t)
}

func ImageBuilderURL(cfg *config.Config, source, version, target string) (string, error) {
	base, ok := config.BaseURL(cfg, source)
	if !ok {
		return "", model.ErrNotFound("SOURCE_NOT_FOUND", "未知发行版：%s", source)
	}
	return targetBase(base, version, target) + "/" + ImageBuilderFilename(source, version, target), nil
}

func Sha256SumsURL(cfg *config.Config, source, version, target string) string {
	base, _ := config.BaseURL(cfg, source)
	return targetBase(base, version, target) + "/sha256sums"
}

// FetchText 带缓存拉取文本资源（如 sha256sums）。失败返回错误。
func (c *Client) FetchText(ctx context.Context, url, key string, ttl time.Duration) (string, error) {
	body, fresh, ok := c.readCache(key, ttl)
	if ok && fresh {
		return string(body), nil
	}
	body, err := c.fetch(ctx, url)
	if err != nil {
		if ok {
			c.log.Warn("拉取文本资源失败，降级使用过期缓存", zap.String("url", url), zap.Error(err))
			return string(body), nil
		}
		return "", err
	}
	c.writeCache(key, body)
	return string(body), nil
}

// Sha256For 从 sha256sums 文本中取文件名对应哈希。
func Sha256For(sums, filename string) string {
	for _, line := range strings.Split(sums, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			name := strings.TrimPrefix(fields[1], "*")
			if name == filename {
				return strings.ToLower(fields[0])
			}
		}
	}
	return ""
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
