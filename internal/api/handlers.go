package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"wct/internal/builder"
	"wct/internal/config"
	"wct/internal/images"
	"wct/internal/model"
	"wct/internal/session"
	"wct/internal/upstream"
)

// ---------- 基础 ----------

func (s *Server) hHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok", "version": Version, "time": time.Now().UTC().Format(time.RFC3339)})
}

func (s *Server) hMeta(c *gin.Context) {
	c.JSON(http.StatusOK, model.MetaResponse{
		Version:     Version,
		RootDir:     config.RootDir,
		ImagesDir:   config.ImagesDir,
		Generations: upstream.AllowedGenerations,
		Snapshot:    true,
		DefaultJobs: s.Cfg.Build.Jobs,
		Limits: model.Limits{
			MaxCustomSources:   s.Cfg.Limits.MaxCustomSources,
			MaxPackageMB:       s.Cfg.Limits.MaxPackageMB,
			MaxArchiveMB:       s.Cfg.Limits.MaxArchiveMB,
			MaxArchiveEntries:  s.Cfg.Limits.MaxArchiveEntries,
			MaxArchiveUncompMB: s.Cfg.Limits.MaxArchiveUncompressedMB,
		},
		MaxArchiveSize: int64(s.Cfg.Limits.MaxArchiveMB) << 20,
	})
}

type sourceItem struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	BaseURL string `json:"baseUrl"`
}

func (s *Server) hSources(c *gin.Context) {
	items := []sourceItem{}
	for _, id := range []string{"openwrt", "immortalwrt"} {
		base, _ := config.BaseURL(s.Cfg, id)
		name := id
		if id == "openwrt" {
			name = "OpenWrt"
		} else if id == "immortalwrt" {
			name = "ImmortalWrt"
		}
		items = append(items, sourceItem{ID: id, Name: name, BaseURL: base})
	}
	c.JSON(http.StatusOK, gin.H{"sources": items})
}

func (s *Server) hVersions(c *gin.Context) {
	source := c.Param("source")
	resp, err := s.Up.Versions(c.Request.Context(), source)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	c.JSON(http.StatusOK, resp)
}

func (s *Server) hProfiles(c *gin.Context) {
	source := c.Param("source")
	version := c.Param("version")
	if _, err := s.Up.ValidateVersion(c.Request.Context(), source, version); err != nil {
		respondError(c, toAPIError(err))
		return
	}
	resp, err := upstream.Models(c.Request.Context(), s.Up, source, version)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	if q := strings.ToLower(strings.TrimSpace(c.Query("q"))); q != "" {
		filtered := make([]model.ModelItem, 0, len(resp.Models))
		for _, m := range resp.Models {
			hay := strings.ToLower(m.Title + " " + m.Vendor + " " + m.Model + " " + m.Target + " " + m.ID)
			if strings.Contains(hay, q) {
				filtered = append(filtered, m)
			}
		}
		resp.Models = filtered
		resp.Count = len(filtered)
	}
	c.JSON(http.StatusOK, resp)
}

func (s *Server) hProfile(c *gin.Context) {
	source := c.Param("source")
	version := c.Param("version")
	target := strings.TrimSpace(c.Query("target"))
	id := strings.TrimSpace(c.Query("id"))
	if target == "" || id == "" {
		badRequest(c, "缺少 target 或 id 查询参数")
		return
	}
	if err := validateTarget(target); err != nil {
		respondError(c, err)
		return
	}
	if _, err := s.Up.ValidateVersion(c.Request.Context(), source, version); err != nil {
		respondError(c, toAPIError(err))
		return
	}
	detail, err := s.Up.ProfileDetail(c.Request.Context(), source, version, target, id)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	c.JSON(http.StatusOK, detail)
}

// validateTarget 只允许形如 x86/64 的两段 target，拒绝路径穿越。
func validateTarget(t string) error {
	if len(t) > 128 || strings.HasPrefix(t, "/") || strings.HasSuffix(t, "/") || strings.Contains(t, "//") {
		return model.ErrBadRequest("非法的 target：%q", t)
	}
	parts := strings.Split(t, "/")
	if len(parts) != 2 {
		return model.ErrBadRequest("非法的 target：%q（应为 arch/subtarget 形式）", t)
	}
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return model.ErrBadRequest("非法的 target：%q", t)
		}
		for _, r := range p {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
				return model.ErrBadRequest("非法的 target：%q", t)
			}
		}
	}
	return nil
}

type catalogResponse struct {
	Count    int            `json:"count"`
	Packages []catalogEntry `json:"packages"`
}

type catalogEntry struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
}

func (s *Server) hCatalog(c *gin.Context) {
	all := s.Cat.All()
	items := make([]catalogEntry, 0, len(all))
	for _, e := range all {
		items = append(items, catalogEntry{Name: e.Name, Description: e.Description, Type: e.Type})
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		filtered := s.Cat.Filter(q)
		items = items[:0]
		for _, e := range filtered {
			items = append(items, catalogEntry{Name: e.Name, Description: e.Description, Type: e.Type})
		}
	}
	c.JSON(http.StatusOK, catalogResponse{Count: len(items), Packages: items})
}

// hCommonPackages 返回常用软件列表（data/common_packages），前端用于“一键添加常用软件”。
func (s *Server) hCommonPackages(c *gin.Context) {
	pkgs := s.CommonPackages
	if pkgs == nil {
		pkgs = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"count": len(pkgs), "packages": pkgs})
}

// ---------- 会话 ----------

type createSessionReq struct {
	Source  string `json:"source"`
	Version string `json:"version"`
	Target  string `json:"target"`
	Profile string `json:"profile"`
}

func (s *Server) hCreateSession(c *gin.Context) {
	var req createSessionReq
	if !bindJSON(c, &req) {
		return
	}
	source := strings.TrimSpace(req.Source)
	version := strings.TrimSpace(req.Version)
	target := strings.TrimSpace(req.Target)
	profile := strings.TrimSpace(req.Profile)
	if source == "" || version == "" || target == "" || profile == "" {
		badRequest(c, "source、version、target、profile 均为必填")
		return
	}
	if _, ok := config.BaseURL(s.Cfg, source); !ok {
		badRequest(c, "未知的发行版：%s", source)
		return
	}
	if err := validateTarget(target); err != nil {
		respondError(c, err)
		return
	}
	if !validProfileID(profile) {
		badRequest(c, "非法的 profile id：%q", profile)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 90*time.Second)
	defer cancel()
	gen, err := s.Up.ValidateVersion(ctx, source, version)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	detail, err := s.Up.ProfileDetail(ctx, source, version, target, profile)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	e, _ := s.Svc.StartSession(builder.PrepareParams{
		Source:       source,
		Version:      version,
		Generation:   gen,
		Target:       target,
		Profile:      profile,
		ProfileTitle: detail.Title,
		Snapshot:     version == upstream.SnapshotVersion,
	})
	e.Lock()
	view := e.View()
	e.Unlock()
	c.JSON(http.StatusCreated, gin.H{"session": view, "reset": false})
}

func validProfileID(s string) bool {
	if s == "" || len(s) > 128 || strings.ContainsAny(s, "/\\ \t\r\n") {
		return false
	}
	return s != "." && s != ".."
}

func (s *Server) hGetSession(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	e.Lock()
	view := e.View()
	e.Unlock()
	c.JSON(http.StatusOK, view)
}

// ---------- 第二步：软件源 ----------

func (s *Server) hPutRepositories(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	var req model.Repositories
	if !bindJSON(c, &req) {
		return
	}
	res, err := s.Svc.ApplyRepositories(c.Request.Context(), e, req)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	c.JSON(http.StatusOK, res)
}

// ---------- 第三步：软件 ----------

func (s *Server) hGetSoftware(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	c.JSON(http.StatusOK, s.Svc.SoftwareView(e))
}

// hAvailableSoftware 返回当前会话软件源中可用的全部软件包（packages.json 中有记录的附带描述与分类）。
func (s *Server) hAvailableSoftware(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Minute)
	defer cancel()
	pkgs, err := s.Svc.AvailablePackages(ctx, e)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	items := make([]catalogEntry, 0, len(pkgs))
	for _, p := range pkgs {
		items = append(items, catalogEntry{Name: p.Name, Description: p.Description, Type: p.Type})
	}
	c.JSON(http.StatusOK, catalogResponse{Count: len(items), Packages: items})
}

type softwareReq struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
}

func (s *Server) hPutSoftware(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	var req softwareReq
	if !bindJSON(c, &req) {
		return
	}
	view, err := s.Svc.UpdateSoftware(e, req.Added, req.Removed)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	c.JSON(http.StatusOK, view)
}

func (s *Server) hUploadPackage(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	maxBytes := int64(s.Cfg.Limits.MaxPackageMB) << 20
	f, hdr, cleanup, ok := readUpload(c, maxBytes)
	if !ok {
		return
	}
	defer cleanup()
	defer f.Close()
	cp, err := s.Svc.UploadPackage(c.Request.Context(), e, hdr.Filename, f, hdr.Size)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	c.JSON(http.StatusCreated, gin.H{"package": cp, "software": s.Svc.SoftwareView(e)})
}

func (s *Server) hDeletePackage(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	view, err := s.Svc.DeletePackage(e, c.Param("pkg"))
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{"software": view})
}

// ---------- 第四步：配置固件 ----------

func (s *Server) hGetConfig(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	view, err := s.Svc.ConfigView(e)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	c.JSON(http.StatusOK, view)
}

func (s *Server) hPutConfig(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	var cfg model.Config
	if !bindJSON(c, &cfg) {
		return
	}
	view, err := s.Svc.SaveConfig(e, cfg)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	c.JSON(http.StatusOK, view)
}

func (s *Server) hUploadConfigFiles(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	maxBytes := int64(s.Cfg.Limits.MaxArchiveMB) << 20
	f, hdr, cleanup, ok := readUpload(c, maxBytes)
	if !ok {
		return
	}
	defer cleanup()
	defer f.Close()
	view, err := s.Svc.UploadConfigFiles(e, hdr.Filename, f, hdr.Size)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	c.JSON(http.StatusOK, view)
}

func (s *Server) hClearConfigFiles(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	view, err := s.Svc.ClearConfigFiles(e)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	c.JSON(http.StatusOK, view)
}

// ---------- 第五步：编译 ----------

func (s *Server) hBuildStart(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	view, err := s.Svc.BuildStart(e)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"build": view.Build})
}

func (s *Server) hBuildStatus(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	c.JSON(http.StatusOK, gin.H{"build": s.Svc.BuildStatus(e)})
}

func (s *Server) hBuildLog(c *gin.Context) {
	e := s.entry(c)
	if e == nil {
		return
	}
	tail := 2000
	if v := c.Query("tail"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			badRequest(c, "tail 参数必须为正整数")
			return
		}
		if n > 10000 {
			n = 10000
		}
		tail = n
	}
	text, err := s.Svc.BuildLog(e, tail)
	if err != nil {
		respondError(c, model.ErrInternal("读取构建日志失败：%v", err))
		return
	}
	c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(text))
}

// ---------- SSE ----------

func (s *Server) hEvents(c *gin.Context) {
	sid := c.Query("session")
	if sid == "" {
		badRequest(c, "缺少 session 查询参数")
		return
	}
	e, ok := s.Mgr.Get(sid)
	if !ok {
		respondError(c, model.ErrNotFound("SESSION_NOT_FOUND", "会话不存在或服务已重启，请从第一步重新选择型号"))
		return
	}
	var since int64
	if v := c.Query("since"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			badRequest(c, "since 参数必须为非负整数")
			return
		}
		since = n
	}
	if le := strings.TrimSpace(c.GetHeader("Last-Event-ID")); le != "" {
		if n, err := strconv.ParseInt(le, 10, 64); err == nil && n >= 0 {
			since = n
		}
	}
	originalSince := since

	w := c.Writer
	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, canFlush := w.(http.Flusher)
	if !canFlush {
		return
	}
	flusher.Flush()

	writeRaw := func(s string) bool {
		if _, err := w.Write([]byte(s)); err != nil {
			return false
		}
		return true
	}
	writeEvent := func(ev session.Event) bool {
		return writeRaw(fmt.Sprintf("id: %d\nevent: %s\ndata: %s\n\n", ev.Seq, ev.Type, ev.Data))
	}

	ctx := c.Request.Context()
	ch, replay, err := e.Bus.Subscribe(since)
	if errors.Is(err, session.ErrTooOld) {
		last := e.Bus.LastSeq()
		if !writeRaw(fmt.Sprintf("id: %d\nevent: resync\ndata: {\"reason\":\"events_too_old\"}\n\n", last)) {
			return
		}
		flusher.Flush()
		ch, replay, err = e.Bus.Subscribe(last)
	}
	if err != nil {
		return
	}
	defer e.Bus.Unsubscribe(ch)

	for _, ev := range replay {
		if !writeEvent(ev) {
			return
		}
	}
	// 首次连接时若准备流程已结束，补发一次终态事件，避免客户端错过。
	if originalSince == 0 {
		e.Lock()
		preparing := e.Preparing
		code := e.PrepareCode
		msg := e.PrepareError
		reused := e.WorkspaceReused
		var view *model.SessionView
		if !preparing && msg == "" {
			view = e.View()
		}
		e.Unlock()
		if !preparing {
			if msg != "" {
				if code == "" {
					code = "PREPARE_FAILED"
				}
				payload := fmt.Sprintf(`{"code":%q,"message":%q}`, code, msg)
				if !writeRaw(fmt.Sprintf("event: prepare/error\ndata: %s\n\n", payload)) {
					return
				}
			} else if view != nil {
				payload, merr := marshalJSON(gin.H{"session": view, "reset": reused})
				if merr == nil {
					if !writeRaw(fmt.Sprintf("event: prepare/done\ndata: %s\n\n", payload)) {
						return
					}
				}
			}
		}
	}
	flusher.Flush()

	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			if !writeEvent(ev) {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			if !writeRaw(": ping\n\n") {
				return
			}
			flusher.Flush()
		}
	}
}

// ---------- 镜像文件 ----------

func (s *Server) hImages(c *gin.Context) {
	files, err := images.List(config.ImagesDir)
	if err != nil {
		s.Log.Error("读取产物目录失败", zap.Error(err))
		respondError(c, model.ErrInternal("读取 %s 失败：%v", config.ImagesDir, err))
		return
	}
	c.JSON(http.StatusOK, model.ImagesResponse{Dir: config.ImagesDir, Files: files})
}

func (s *Server) hImagesClean(c *gin.Context) {
	n, err := images.Clean(config.ImagesDir)
	if err != nil {
		s.Log.Error("清理产物目录失败", zap.Error(err))
		respondError(c, model.ErrInternal("清理 %s 失败：%v", config.ImagesDir, err))
		return
	}
	s.Log.Info("已清理产物目录", zap.Int("removed", n), zap.String("requestId", c.GetString("requestId")))
	files, lerr := images.List(config.ImagesDir)
	if lerr != nil {
		files = nil
	}
	c.JSON(http.StatusOK, gin.H{"removed": n, "dir": config.ImagesDir, "files": files})
}

func (s *Server) hImageDownload(c *gin.Context) {
	name := c.Param("name")
	p, err := images.Resolve(config.ImagesDir, name)
	if err != nil {
		respondError(c, toAPIError(err))
		return
	}
	info, err := os.Stat(p)
	if err != nil {
		respondError(c, model.ErrNotFound("IMAGE_NOT_FOUND", "文件 %s 不存在", name))
		return
	}
	c.Header("Content-Type", "application/octet-stream")
	c.Header("Content-Length", strconv.FormatInt(info.Size(), 10))
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	c.Header("Cache-Control", "no-store")
	c.File(p)
}

// ---------- 小工具 ----------

func marshalJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}
