package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"mime/multipart"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"wct/internal/builder"
	"wct/internal/catalog"
	"wct/internal/config"
	"wct/internal/model"
	"wct/internal/session"
	"wct/internal/upstream"
)

// Version 是服务版本号，构建时可通过 -ldflags 覆盖。
var Version = "1.0.0"

// Server 聚合 API 依赖。
type Server struct {
	Cfg            *config.Config
	Log            *zap.Logger
	Up             *upstream.Client
	Cat            *catalog.Catalog
	Svc            *builder.Service
	Mgr            *session.Manager
	WebFS          fs.FS
	CommonPackages []string
}

func (s *Server) Router() *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.Use(s.mwRecover(), s.mwRequestID(), s.mwAccessLog(), s.mwClientHeader())

	api := r.Group("/api/v1")
	api.GET("/health", s.hHealth)
	api.GET("/meta", s.hMeta)
	api.GET("/sources", s.hSources)
	api.GET("/sources/:source/versions", s.hVersions)
	api.GET("/sources/:source/versions/:version/profiles", s.hProfiles)
	api.GET("/sources/:source/versions/:version/profile", s.hProfile)
	api.GET("/catalog", s.hCatalog)
	api.GET("/common-packages", s.hCommonPackages)

	api.POST("/sessions", s.hCreateSession)
	api.GET("/sessions/:id", s.hGetSession)
	api.PUT("/sessions/:id/repositories", s.hPutRepositories)
	api.GET("/sessions/:id/software", s.hGetSoftware)
	api.GET("/sessions/:id/software/available", s.hAvailableSoftware)
	api.PUT("/sessions/:id/software", s.hPutSoftware)
	api.POST("/sessions/:id/packages", s.hUploadPackage)
	api.DELETE("/sessions/:id/packages/:pkg", s.hDeletePackage)
	api.GET("/sessions/:id/config", s.hGetConfig)
	api.PUT("/sessions/:id/config", s.hPutConfig)
	api.POST("/sessions/:id/config/files", s.hUploadConfigFiles)
	api.DELETE("/sessions/:id/config/files", s.hClearConfigFiles)
	api.POST("/sessions/:id/build", s.hBuildStart)
	api.GET("/sessions/:id/build", s.hBuildStatus)
	api.GET("/sessions/:id/build/log", s.hBuildLog)

	api.GET("/events", s.hEvents)

	api.GET("/images", s.hImages)
	api.POST("/images/clean", s.hImagesClean)
	api.GET("/images/:name/download", s.hImageDownload)

	// 静态前端（SPA 回退到 index.html）
	r.NoRoute(s.hStatic)
	return r
}

// ---------- 错误响应 ----------

type errorBody struct {
	Error *model.Error `json:"error"`
}

func respondError(c *gin.Context, err error) {
	var me *model.Error
	if !errors.As(err, &me) {
		me = model.ErrInternal("服务器内部错误")
	}
	if me.Status == 0 {
		me.Status = http.StatusInternalServerError
	}
	c.AbortWithStatusJSON(me.Status, errorBody{Error: me})
}

func badRequest(c *gin.Context, format string, args ...any) {
	respondError(c, model.ErrBadRequest(format, args...))
}

func internal(c *gin.Context, format string, args ...any) {
	respondError(c, model.ErrInternal(format, args...))
}

func toAPIError(err error) error {
	var me *model.Error
	if errors.As(err, &me) {
		return me
	}
	return model.ErrInternal("%v", err)
}

// ---------- 中间件 ----------

func (s *Server) mwRequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		b := make([]byte, 6)
		if _, err := rand.Read(b); err != nil {
			hex.Encode(b, []byte(time.Now().String()[:6]))
		}
		id := hex.EncodeToString(b)
		c.Set("requestId", id)
		c.Header("X-Request-Id", id)
		c.Next()
	}
}

func (s *Server) mwRecover() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				s.Log.Error("handler panic",
					zap.String("requestId", c.GetString("requestId")),
					zap.Any("panic", rec),
					zap.Stack("stack"),
				)
				if !c.Writer.Written() {
					respondError(c, model.ErrInternal("服务器内部错误"))
				}
				c.Abort()
			}
		}()
		c.Next()
	}
}

func (s *Server) mwAccessLog() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		fields := []zap.Field{
			zap.String("requestId", c.GetString("requestId")),
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
			zap.Int64("latencyMs", time.Since(start).Milliseconds()),
		}
		if sid := c.Param("id"); sid != "" {
			fields = append(fields, zap.String("sessionId", sid))
		}
		s.Log.Info("http", fields...)
	}
}

// mwClientHeader 要求所有写操作（非 GET/HEAD/OPTIONS）携带 X-WCT-Client: web。
func (s *Server) mwClientHeader() gin.HandlerFunc {
	return func(c *gin.Context) {
		p := c.Request.URL.Path
		if !strings.HasPrefix(p, "/api/") {
			c.Next()
			return
		}
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		if c.GetHeader("X-WCT-Client") != "web" {
			respondError(c, model.ErrBadRequest("缺少或非法的 X-WCT-Client 请求头"))
			return
		}
		c.Next()
	}
}

// ---------- 请求辅助 ----------

const maxJSONBody = 1 << 20

// bindJSON 解析请求体，失败时已写入响应并返回 false。
func bindJSON(c *gin.Context, out any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxJSONBody)
	dec := json.NewDecoder(c.Request.Body)
	if err := dec.Decode(out); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			respondError(c, model.ErrBadRequest("请求体过大（上限 1MB）"))
		} else {
			respondError(c, model.ErrBadRequest("请求体不是合法的 JSON"))
		}
		return false
	}
	return true
}

// readUpload 读取 multipart 字段 file，校验失败时已写入响应并返回 ok=false。
// 调用方负责调用 cleanup（若不为 nil）。
func readUpload(c *gin.Context, maxBytes int64) (multipart.File, *multipart.FileHeader, func(), bool) {
	if maxBytes <= 0 {
		maxBytes = 200 << 20
	}
	ct := c.GetHeader("Content-Type")
	if !strings.HasPrefix(ct, "multipart/form-data") {
		respondError(c, model.ErrBadRequest("请使用 multipart/form-data 上传文件（字段名 file）"))
		return nil, nil, nil, false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes+(4<<20))
	if err := c.Request.ParseMultipartForm(8 << 20); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			respondError(c, model.NewError(422, "ARCHIVE_TOO_LARGE", "上传文件超过大小限制"))
			return nil, nil, nil, false
		}
		if strings.Contains(err.Error(), "request body too large") {
			respondError(c, model.NewError(422, "ARCHIVE_TOO_LARGE", "上传文件超过大小限制"))
			return nil, nil, nil, false
		}
		respondError(c, model.ErrBadRequest("上传表单解析失败：%v", err))
		return nil, nil, nil, false
	}
	cleanup := func() {
		if c.Request.MultipartForm != nil {
			_ = c.Request.MultipartForm.RemoveAll()
		}
	}
	f, hdr, err := c.Request.FormFile("file")
	if err != nil {
		cleanup()
		respondError(c, model.ErrBadRequest("缺少上传文件字段 file"))
		return nil, nil, nil, false
	}
	if hdr.Size > maxBytes {
		_ = f.Close()
		cleanup()
		respondError(c, model.NewError(422, "ARCHIVE_TOO_LARGE", "上传文件超过大小限制（%d MB）", maxBytes>>20))
		return nil, nil, nil, false
	}
	return f, hdr, cleanup, true
}

// entry 从路径参数 :id 获取会话；不存在时已写入 404 并返回 nil。
func (s *Server) entry(c *gin.Context) *session.Entry {
	id := c.Param("id")
	e, ok := s.Mgr.Get(id)
	if !ok {
		respondError(c, model.ErrNotFound("SESSION_NOT_FOUND", "会话不存在或服务已重启，请从第一步重新选择型号"))
		return nil
	}
	return e
}

// ---------- 静态资源 ----------

func (s *Server) hStatic(c *gin.Context) {
	p := c.Request.URL.Path
	if strings.HasPrefix(p, "/api/") || strings.HasPrefix(p, "/api") && (p == "/api" || strings.HasPrefix(p, "/api/")) {
		respondError(c, model.ErrNotFound("ROUTE_NOT_FOUND", "接口不存在：%s", p))
		return
	}
	if s.WebFS == nil {
		c.String(http.StatusNotFound, "前端资源未构建")
		return
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		respondError(c, model.ErrNotFound("ROUTE_NOT_FOUND", "接口不存在：%s", p))
		return
	}
	clean := strings.TrimPrefix(path.Clean(p), "/")
	if clean != "" && clean != "." && !strings.HasPrefix(clean, "..") {
		if f, err := s.WebFS.Open(clean); err == nil {
			info, serr := f.Stat()
			_ = f.Close()
			if serr == nil && !info.IsDir() {
				if strings.HasPrefix(clean, "assets/") {
					c.Header("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					c.Header("Cache-Control", "no-cache")
				}
				c.FileFromFS(clean, http.FS(s.WebFS))
				return
			}
		}
	}
	// SPA 回退
	index, err := fs.ReadFile(s.WebFS, "index.html")
	if err != nil {
		c.String(http.StatusNotFound, "前端资源未构建")
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/html; charset=utf-8", index)
}
