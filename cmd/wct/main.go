// Command wct 是 WCT（OpenWrt Customization Tools）的后端入口。
//
// 单进程同时提供 REST API、SSE 推送与内嵌的前端静态资源。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"go.uber.org/zap"

	"wct/internal/api"
	"wct/internal/builder"
	"wct/internal/catalog"
	"wct/internal/config"
	"wct/internal/images"
	"wct/internal/logging"
	"wct/internal/session"
	"wct/internal/upstream"
	"wct/internal/webui"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "wct:", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		cfgPath     = flag.String("config", "", "配置文件路径（默认 ./config.yaml 或 /etc/wct/config.yaml，也可用 WCT_CONFIG 指定）")
		catalogPath = flag.String("catalog", "data/packages.json", "可选软件目录 JSON 路径")
		commonPath  = flag.String("common-packages", "data/common_packages", "常用软件列表路径（每行一个包名）")
		staticDir   = flag.String("static", "", "使用磁盘上的前端静态目录（开发用；为空则使用内嵌资源）")
		listen      = flag.String("listen", "", "覆盖监听地址，例如 127.0.0.1:8088")
		showVersion = flag.Bool("version", false, "打印版本后退出")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("wct %s\n", api.Version)
		return nil
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	if *listen != "" {
		cfg.Server.Listen = *listen
	}
	if err := config.EnsureDirs(); err != nil {
		return err
	}
	if err := images.EnsureDir(config.ImagesDir); err != nil {
		return err
	}

	logger, closeLog, err := logging.Init(cfg.Log.Level, cfg.Log.Dir, cfg.Log.Console)
	if err != nil {
		return fmt.Errorf("初始化日志失败: %w", err)
	}
	defer func() {
		_ = logger.Sync()
		closeLog()
	}()

	cat, err := catalog.New(*catalogPath)
	if err != nil {
		return fmt.Errorf("加载软件目录失败: %w", err)
	}
	logger.Info("软件目录已加载", zap.String("path", *catalogPath), zap.Int("entries", len(cat.All())))

	commonPkgs, err := catalog.LoadCommonPackages(*commonPath)
	if err != nil {
		if os.IsNotExist(err) {
			logger.Warn("常用软件列表文件不存在，一键添加常用软件将无可用条目", zap.String("path", *commonPath))
			commonPkgs = nil
		} else {
			return fmt.Errorf("加载常用软件列表失败: %w", err)
		}
	} else {
		logger.Info("常用软件列表已加载", zap.String("path", *commonPath), zap.Int("entries", len(commonPkgs)))
	}

	up := upstream.New(cfg, logger)
	mgr := session.NewManager(logger)
	svc := builder.NewService(cfg, logger, up, cat, mgr)

	var webFS fs.FS
	if *staticDir != "" {
		webFS = os.DirFS(*staticDir)
		if _, err := fs.Stat(webFS, "index.html"); err != nil {
			logger.Warn("静态目录中没有 index.html，页面将不可用", zap.String("dir", *staticDir))
		}
	} else {
		sub, err := webui.Dist()
		if err != nil {
			return fmt.Errorf("初始化内嵌前端资源失败: %w", err)
		}
		webFS = sub
	}

	srv := &api.Server{Cfg: cfg, Log: logger, Up: up, Cat: cat, Svc: svc, Mgr: mgr, WebFS: webFS, CommonPackages: commonPkgs}
	httpSrv := &http.Server{
		Addr:              cfg.Server.Listen,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
		// 不设 WriteTimeout：SSE 长连接需要。
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger.Info("WCT 启动",
		zap.String("version", api.Version),
		zap.String("listen", cfg.Server.Listen),
		zap.String("rootDir", config.RootDir),
		zap.String("imagesDir", config.ImagesDir),
		zap.Int("jobs", cfg.Build.Jobs),
	)

	serveErr := make(chan error, 1)
	go func() {
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
			return
		}
		serveErr <- nil
	}()

	select {
	case err := <-serveErr:
		if err != nil {
			return fmt.Errorf("HTTP 服务异常退出: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	logger.Info("收到退出信号，正在优雅关闭")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		logger.Warn("HTTP 服务关闭超时", zap.Error(err))
	}
	// 先停 HTTP，再终止可能运行中的编译进程组。
	svc.Shutdown(10 * time.Second)
	logger.Info("WCT 已退出")
	return nil
}

var _ = filepath.Join
