package builder

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"wct/internal/model"
	"wct/internal/session"
)

type PresetDef struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Line2512    string `json:"line2512"` // 含 {arch}
	Line2410    string `json:"line2410"` // 含 {arch}
	Key2512     string `json:"key2512"`
	Key2410     string `json:"key2410"`
	KeyName2512 string `json:"keyName2512"`
	KeyName2410 string `json:"keyName2410"`
}

var Presets = []PresetDef{
	{
		ID: "dllkids", Name: "dllkids 软件源",
		Line2512:    "https://down.dllkids.xyz/openwrt-feed/25.12/{arch}/packages.adb",
		Line2410:    "src/gz dllkids_feed https://down.dllkids.xyz/openwrt-feed/24.10/{arch}/Packages.gz",
		Key2512:     "https://down.dllkids.xyz/openwrt-feed/keys/dllkids-feed.pub.pem",
		Key2410:     "https://down.dllkids.xyz/openwrt-feed/keys/dllkids-feed.pub",
		KeyName2512: "dllkids-feed.pub.pem",
		KeyName2410: "dllkids-feed.pub",
	},
	{
		ID: "eamonxg", Name: "eamonxg 软件源",
		Line2512:    "https://openwrt.eamonxg.fun/snapshots/apk/packages.adb",
		Line2410:    "src/gz eamonxg https://openwrt.eamonxg.fun/snapshots/opkg",
		Key2512:     "https://openwrt.eamonxg.fun/eamonxg.pem",
		Key2410:     "https://openwrt.eamonxg.fun/eamonxg.pub",
		KeyName2512: "eamonxg.pem",
		KeyName2410: "eamonxg.pub",
	},
}

func PresetByID(id string) *PresetDef {
	for i := range Presets {
		if Presets[i].ID == id {
			return &Presets[i]
		}
	}
	return nil
}

var (
	keyFileNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+~-]*$`)
	feedNameRe    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	hexFingerRe   = regexp.MustCompile(`^[0-9a-fA-F]{8,64}$`)
)

const pemHeader = "-----BEGIN PUBLIC KEY-----"

// PresetLine 返回某预设在指定代际与架构下的仓库行。
func PresetLine(p *PresetDef, generation, arch string) string {
	if generation == "24.10" {
		return strings.ReplaceAll(p.Line2410, "{arch}", arch)
	}
	return strings.ReplaceAll(p.Line2512, "{arch}", arch)
}

// CustomRepoLine 生成自定义源仓库行，返回仓库行与规范化的源 URL 和 feed 名称。
func CustomRepoLine(generation, rawURL, name string) (line string, urlOut string, feedName string, err error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" || len(rawURL) > 512 {
		return "", "", "", model.ErrBadRequest("源地址不能为空且不超过 512 字符")
	}
	if generation == "24.10" {
		feedName = name
		if strings.HasPrefix(rawURL, "src/gz ") {
			fields := strings.Fields(rawURL)
			if len(fields) != 3 {
				return "", "", "", model.ErrBadRequest("24.10 自定义源格式应为“URL”或“src/gz 名称 URL”")
			}
			if !feedNameRe.MatchString(fields[1]) {
				return "", "", "", model.ErrBadRequest("24.10 自定义源名称 %q 非法（仅允许字母、数字、_ . -）", fields[1])
			}
			feedName = fields[1]
			rawURL = fields[2]
		}
		u, perr := url.Parse(rawURL)
		if perr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.ContainsAny(rawURL, " \t\r\n") {
			return "", "", "", model.ErrBadRequest("源地址必须以 http:// 或 https:// 开头且不能包含空白")
		}
		rawURL = strings.TrimRight(rawURL, "/")
		lineURL := rawURL
		if !strings.HasSuffix(rawURL, "Packages.gz") {
			lineURL += "/Packages.gz"
		}
		return "src/gz " + feedName + " " + lineURL, rawURL, feedName, nil
	}
	u, perr := url.Parse(rawURL)
	if perr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.ContainsAny(rawURL, " \t\r\n") {
		return "", "", "", model.ErrBadRequest("源地址必须以 http:// 或 https:// 开头且不能包含空白")
	}
	return rawURL, rawURL, "", nil
}

type keySpec struct {
	name    string
	gen     string // 非空表示明确代际（预设按会话代际填充）
	custom  string // 自定义源名称（错误定位用）
	url     string
	content []byte
}

func (k keySpec) label() string {
	if k.custom != "" {
		return "自定义源 " + k.custom
	}
	return "预置源 key " + k.name
}

// ApplyRepositories 全量、原子、幂等地应用软件源。
func (s *Service) ApplyRepositories(ctx context.Context, e *session.Entry, req model.Repositories) (*model.RepositoriesResult, error) {
	e.Lock()
	workDir := e.S.WorkDir
	generation := e.S.Generation
	arch := e.S.Arch
	snap := e.S.Snapshot
	e.Unlock()
	if workDir == "" {
		return nil, model.ErrConflict("SESSION_NOT_READY", "会话尚未准备完成，请等待第一步完成后再应用软件源")
	}
	bl, err := ReadBaseline(workDir)
	if err != nil {
		return nil, model.ErrInternal("读取 baseline 失败：%v", err)
	}
	if len(req.Custom) > s.Cfg.Limits.MaxCustomSources {
		return nil, model.ErrBadRequest("自定义软件源最多 %d 个", s.Cfg.Limits.MaxCustomSources)
	}

	// ---------- 校验并生成仓库行 ----------
	presetsOut := []string{}
	seenPreset := map[string]bool{}
	repoLines := []string{}
	keySpecs := []keySpec{}
	for _, id := range req.Presets {
		if seenPreset[id] {
			continue
		}
		p := PresetByID(id)
		if p == nil {
			return nil, model.ErrBadRequest("未知的预置软件源：%s", id)
		}
		seenPreset[id] = true
		presetsOut = append(presetsOut, id)
		repoLines = append(repoLines, PresetLine(p, generation, arch))
		if generation == "24.10" {
			keySpecs = append(keySpecs, keySpec{gen: "24.10", url: p.Key2410})
		} else {
			keySpecs = append(keySpecs, keySpec{gen: "25.12", name: p.KeyName2512, url: p.Key2512})
		}
	}

	type customOut struct {
		name    string
		gen     string
		url     string
		keyType string
		keyVal  string
	}
	customs := []customOut{}
	for i, c := range req.Custom {
		name := fmt.Sprintf("custom%d", i+1)
		gen := strings.TrimSpace(c.Generation)
		if gen != "25.12" && gen != "24.10" {
			return nil, model.NewError(422, "SOURCE_GENERATION_MISMATCH",
				"自定义源 %s 未明确选择 25.12 或 24.10 代际，请按固件版本选择", name).
				WithDetails(map[string]any{"sourceName": name})
		}
		if gen != generation {
			cur := generation
			if snap {
				cur = generation + " 快照"
			}
			return nil, model.NewError(422, "SOURCE_GENERATION_MISMATCH",
				"当前固件为 %s 代，自定义源 %s 填写的是 %s 代，不匹配", cur, name, gen).
				WithDetails(map[string]any{"sourceName": name, "expected": generation, "got": gen})
		}
		line, normURL, feedName, cerr := CustomRepoLine(gen, c.URL, name)
		if cerr != nil {
			if me, ok := cerr.(*model.Error); ok {
				me.Message = fmt.Sprintf("自定义源 %s：%s", name, me.Message)
				return nil, me.WithDetails(map[string]any{"sourceName": name})
			}
			return nil, cerr
		}
		keyType := strings.TrimSpace(c.KeyType)
		if keyType != "url" && keyType != "content" {
			return nil, model.ErrBadRequest("自定义源 %s：key 方式必须为地址（url）或内容（content）", name)
		}
		keyVal := c.KeyValue
		if strings.TrimSpace(keyVal) == "" {
			return nil, model.NewError(422, "INVALID_KEY", "自定义源 %s 缺少 key（地址或内容）", name).
				WithDetails(map[string]any{"sourceName": name})
		}
		if len(keyVal) > 64<<10 {
			return nil, model.ErrBadRequest("自定义源 %s：key 内容不能超过 64KB", name)
		}
		ks := keySpec{gen: gen, custom: name}
		if keyType == "url" {
			ku := strings.TrimSpace(keyVal)
			pu, perr := url.Parse(ku)
			if perr != nil || (pu.Scheme != "http" && pu.Scheme != "https") || pu.Host == "" {
				return nil, model.ErrBadRequest("自定义源 %s：key 地址必须以 http:// 或 https:// 开头", name)
			}
			ks.url = ku
			if gen == "25.12" {
				ks.name = path.Base(pu.Path)
				if ks.name == "." || ks.name == "/" || ks.name == "" {
					ks.name = name + ".pem"
				}
			}
		} else {
			ks.content = []byte(keyVal)
			if gen == "25.12" {
				ks.name = name + ".pem"
			}
		}
		if gen == "25.12" && !keyFileNameRe.MatchString(ks.name) {
			return nil, model.NewError(422, "INVALID_KEY", "自定义源 %s：无法从 key 地址推导出合法文件名", name).
				WithDetails(map[string]any{"sourceName": name})
		}
		keySpecs = append(keySpecs, ks)
		repoLines = append(repoLines, line)
		customs = append(customs, customOut{name: name, gen: gen, url: normURL, keyType: keyType, keyVal: keyVal})
		if gen == "24.10" && feedName != "" && feedName != name && feedName != "wct" {
			// 用户显式指定了 feed 名：把仓库行中的 feed 名替换为指定值
			cn := strings.LastIndex(repoLines[len(repoLines)-1], " "+normURL)
			if cn > 0 {
				repoLines[len(repoLines)-1] = "src/gz " + feedName + repoLines[len(repoLines)-1][cn:]
			}
		}
	}
	_ = arch

	// ---------- 拉取并校验 key 到临时区 ----------
	tmp, err := freshTmp(workDir)
	if err != nil {
		return nil, model.ErrInternal("创建临时目录失败：%v", err)
	}
	keyTmp := filepath.Join(tmp, "keys")
	_ = os.MkdirAll(keyTmp, 0o755)
	staged := map[string][]byte{}
	for i := range keySpecs {
		ks := &keySpecs[i]
		data, kerr := s.resolveKey(ctx, ks, fmt.Sprintf("k%02d", i), keyTmp, workDir)
		if kerr != nil {
			_ = os.RemoveAll(tmp)
			return nil, kerr
		}
		if prev, dup := staged[ks.name]; dup {
			if string(prev) != string(data) {
				_ = os.RemoveAll(tmp)
				return nil, model.NewError(422, "INVALID_KEY", "多个软件源使用了同名但内容不同的 key 文件：%s", ks.name).
					WithDetails(map[string]any{"sourceName": ks.custom})
			}
			continue
		}
		staged[ks.name] = data
	}

	// ---------- 组装仓库内容 ----------
	base := bl.RepoContent
	if base != "" && !strings.HasSuffix(base, "\n") {
		base += "\n"
	}
	content := base + strings.Join(repoLines, "\n")
	if len(repoLines) > 0 {
		content += "\n"
	}
	repoFile := bl.RepoFile
	if repoFile == "" {
		repoFile = model.RepositoryFile(generation)
	}

	// ---------- 落盘 ----------
	repoTmp := filepath.Join(tmp, "repo.new")
	if err := os.WriteFile(repoTmp, []byte(content), 0o644); err != nil {
		_ = os.RemoveAll(tmp)
		return nil, model.ErrInternal("写入仓库文件失败：%v", err)
	}
	if err := os.Rename(repoTmp, filepath.Join(workDir, repoFile)); err != nil {
		_ = os.RemoveAll(tmp)
		return nil, model.ErrInternal("替换仓库文件失败：%v", err)
	}
	keysDir := filepath.Join(workDir, "keys")
	_ = os.MkdirAll(keysDir, 0o755)
	keysList := []string{}
	keepKeys := map[string]bool{}
	for _, k := range bl.Keys {
		keySet(keepKeys, k)
	}
	for name, data := range staged {
		keyNew := filepath.Join(keyTmp, name+".new")
		if werr := os.WriteFile(keyNew, data, 0o644); werr != nil {
			_ = os.RemoveAll(tmp)
			return nil, model.ErrInternal("写入 key 失败：%v", werr)
		}
		if rerr := os.Rename(keyNew, filepath.Join(keysDir, name)); rerr != nil {
			_ = os.RemoveAll(tmp)
			return nil, model.ErrInternal("安装 key 失败：%v", rerr)
		}
		keySet(keepKeys, name)
	}
	if rerr := removeNotIn(keysDir, mapKeys(keepKeys)); rerr != nil {
		_ = os.RemoveAll(tmp)
		return nil, model.ErrInternal("清理旧 key 失败：%v", rerr)
	}
	_ = os.RemoveAll(tmp)
	for k := range keepKeys {
		keysList = append(keysList, k)
	}
	sort.Strings(keysList)

	// ---------- 更新会话 ----------
	outCustom := make([]model.CustomSource, 0, len(customs))
	for _, c := range customs {
		outCustom = append(outCustom, model.CustomSource{Generation: c.gen, URL: c.url, KeyType: c.keyType, KeyValue: c.keyVal, Name: c.name})
	}
	e.Lock()
	e.S.Repositories = model.Repositories{Presets: presetsOut, Custom: outCustom}
	if e.S.MaxStep < 2 {
		e.S.MaxStep = 2
	}
	serr := e.Save()
	e.Unlock()
	if serr != nil {
		return nil, model.ErrInternal("保存会话失败：%v", serr)
	}
	return &model.RepositoriesResult{RepositoryFile: repoFile, Content: content, Keys: keysList, Generation: generation}, nil
}

func keySet(m map[string]bool, k string) { m[k] = true }

func mapKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// resolveKey 获取 key 内容并校验。24.10 会用 usign 计算指纹并回填 ks.name。
func (s *Service) resolveKey(ctx context.Context, ks *keySpec, tmpName, keyTmp, workDir string) ([]byte, error) {
	var data []byte
	var err error
	if ks.content != nil {
		data = ks.content
	} else {
		data, err = s.fetchSmall(ctx, ks.url)
		if err != nil {
			return nil, model.NewError(422, "INVALID_KEY", "获取 key 失败（%s）：%v", ks.label(), err).
				WithDetails(map[string]any{"sourceName": ks.custom})
		}
	}
	if ks.gen == "24.10" {
		p := filepath.Join(keyTmp, tmpName+".pub")
		if werr := os.WriteFile(p, data, 0o600); werr != nil {
			return nil, model.ErrInternal("写入临时 key 失败：%v", werr)
		}
		usign := filepath.Join(workDir, "staging_dir", "host", "bin", "usign")
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		out, uerr := exec.CommandContext(cctx, usign, "-F", "-p", p).Output()
		_ = os.Remove(p)
		if uerr != nil {
			return nil, model.NewError(422, "INVALID_KEY", "key 文件不是合法的 usign 公钥（%s），无法计算指纹", ks.label()).
				WithDetails(map[string]any{"sourceName": ks.custom})
		}
		fields := strings.Fields(strings.TrimSpace(string(out)))
		if len(fields) == 0 || !hexFingerRe.MatchString(fields[len(fields)-1]) {
			return nil, model.NewError(422, "INVALID_KEY", "无法从 key 文件（%s）计算有效指纹", ks.label()).
				WithDetails(map[string]any{"sourceName": ks.custom})
		}
		ks.name = fields[len(fields)-1]
		return data, nil
	}
	// 25.12：apk PEM 公钥
	if !strings.Contains(string(data), pemHeader) {
		return nil, model.NewError(422, "INVALID_KEY", "key 内容不是 PEM 公钥（缺少 %s）（%s）", pemHeader, ks.label()).
			WithDetails(map[string]any{"sourceName": ks.custom})
	}
	return data, nil
}

// fetchSmall 下载小文件（key），限制 256KB。
func (s *Service) fetchSmall(ctx context.Context, rawURL string) ([]byte, error) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(cctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("地址非法")
	}
	req.Header.Set("User-Agent", "WCT/1.0")
	resp, err := s.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("下载失败：%v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("下载失败：HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10+1))
	if err != nil {
		return nil, fmt.Errorf("读取失败：%v", err)
	}
	if len(b) > 256<<10 {
		return nil, fmt.Errorf("文件过大（超过 256KB）")
	}
	if len(b) == 0 {
		return nil, fmt.Errorf("内容为空")
	}
	return b, nil
}

// 确保 errors 包被使用（exec 错误判断扩展位）。
var _ = errors.As
