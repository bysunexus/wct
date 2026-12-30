package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// 固定目录（需求约定，不可配置）。
const (
	RootDir      = "/bwrtbuilder"
	ImagesDir    = "/bwrtimages"
	CacheDir     = RootDir + "/.cache"
	SessionDir   = ".wct"
	MaxCustomSrc = 20
)

type UpstreamTTL struct {
	Versions time.Duration `mapstructure:"versions"`
	Overview time.Duration `mapstructure:"overview"`
	Profiles time.Duration `mapstructure:"profiles"`
	Index    time.Duration `mapstructure:"index"`
}

type Upstream struct {
	OpenWrtBase     string        `mapstructure:"openwrt_base"`
	ImmortalWrtBase string        `mapstructure:"immortalwrt_base"`
	Timeout         time.Duration `mapstructure:"timeout"`
	Retries         int           `mapstructure:"retries"`
	TTL             UpstreamTTL   `mapstructure:"ttl"`
}

type Build struct {
	Jobs int `mapstructure:"jobs"`
}

type Log struct {
	Level   string `mapstructure:"level"`
	Dir     string `mapstructure:"dir"`
	Console bool   `mapstructure:"console"`
}

type Limits struct {
	MaxCustomSources         int `mapstructure:"max_custom_sources"`
	MaxPackageMB             int `mapstructure:"max_package_mb"`
	MaxArchiveMB             int `mapstructure:"max_archive_mb"`
	MaxArchiveEntries        int `mapstructure:"max_archive_entries"`
	MaxArchiveUncompressedMB int `mapstructure:"max_archive_uncompressed_mb"`
}

type Server struct {
	Listen string `mapstructure:"listen"`
}

type Config struct {
	Server   Server   `mapstructure:"server"`
	Upstream Upstream `mapstructure:"upstream"`
	Build    Build    `mapstructure:"build"`
	Log      Log      `mapstructure:"log"`
	Limits   Limits   `mapstructure:"limits"`
}

func defaults() *viper.Viper {
	v := viper.New()
	v.SetDefault("server.listen", "0.0.0.0:8080")
	v.SetDefault("upstream.openwrt_base", "https://downloads.openwrt.org")
	v.SetDefault("upstream.immortalwrt_base", "https://downloads.immortalwrt.org")
	v.SetDefault("upstream.timeout", "30s")
	v.SetDefault("upstream.retries", 2)
	v.SetDefault("upstream.ttl.versions", "30m")
	v.SetDefault("upstream.ttl.overview", "1h")
	v.SetDefault("upstream.ttl.profiles", "1h")
	v.SetDefault("upstream.ttl.index", "30m")
	v.SetDefault("build.jobs", 0)
	v.SetDefault("log.level", "info")
	v.SetDefault("log.dir", "/var/log/wct")
	v.SetDefault("log.console", true)
	v.SetDefault("limits.max_custom_sources", MaxCustomSrc)
	v.SetDefault("limits.max_package_mb", 200)
	v.SetDefault("limits.max_archive_mb", 512)
	v.SetDefault("limits.max_archive_entries", 10000)
	v.SetDefault("limits.max_archive_uncompressed_mb", 1024)
	v.SetEnvPrefix("WCT")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	return v
}

// Load 按 环境变量 > 配置文件 > 默认值 加载配置。
// 配置文件查找顺序：显式 path / WCT_CONFIG 环境变量 → ./config.yaml → /etc/wct/config.yaml。
func Load(path string) (*Config, error) {
	v := defaults()
	if path == "" {
		path = os.Getenv("WCT_CONFIG")
	}
	if path != "" {
		v.SetConfigFile(path)
	} else {
		v.SetConfigName("config")
		v.SetConfigType("yaml")
		v.AddConfigPath(".")
		v.AddConfigPath("/etc/wct")
	}
	if err := v.ReadInConfig(); err != nil {
		var nf viper.ConfigFileNotFoundError
		if path != "" || !errors.As(err, &nf) {
			if path != "" || !os.IsNotExist(err) {
				if _, statErr := os.Stat(v.ConfigFileUsed()); statErr == nil || path != "" {
					return nil, fmt.Errorf("读取配置文件失败: %w", err)
				}
			}
		}
	}
	cfg := &Config{}
	if err := v.Unmarshal(cfg); err != nil {
		return nil, fmt.Errorf("解析配置失败: %w", err)
	}
	// viper 的 Unmarshal 不会把字符串形式的 duration 转成 time.Duration 的可靠途径，这里显式解析。
	if d, err := time.ParseDuration(v.GetString("upstream.timeout")); err == nil && d > 0 {
		cfg.Upstream.Timeout = d
	}
	cfg.Upstream.TTL.Versions = parseDur(v.GetString("upstream.ttl.versions"), 30*time.Minute)
	cfg.Upstream.TTL.Overview = parseDur(v.GetString("upstream.ttl.overview"), time.Hour)
	cfg.Upstream.TTL.Profiles = parseDur(v.GetString("upstream.ttl.profiles"), time.Hour)
	cfg.Upstream.TTL.Index = parseDur(v.GetString("upstream.ttl.index"), 30*time.Minute)
	if cfg.Upstream.Timeout <= 0 {
		cfg.Upstream.Timeout = 30 * time.Second
	}
	if cfg.Upstream.Retries < 0 {
		cfg.Upstream.Retries = 0
	}
	if cfg.Build.Jobs <= 0 {
		cfg.Build.Jobs = defaultJobs()
	}
	if cfg.Limits.MaxCustomSources <= 0 || cfg.Limits.MaxCustomSources > MaxCustomSrc {
		cfg.Limits.MaxCustomSources = MaxCustomSrc
	}
	if cfg.Limits.MaxPackageMB <= 0 {
		cfg.Limits.MaxPackageMB = 200
	}
	if cfg.Limits.MaxArchiveMB <= 0 {
		cfg.Limits.MaxArchiveMB = 512
	}
	if cfg.Limits.MaxArchiveEntries <= 0 {
		cfg.Limits.MaxArchiveEntries = 10000
	}
	if cfg.Limits.MaxArchiveUncompressedMB <= 0 {
		cfg.Limits.MaxArchiveUncompressedMB = 1024
	}
	cfg.Server.Listen = strings.TrimSpace(cfg.Server.Listen)
	if cfg.Server.Listen == "" {
		cfg.Server.Listen = "0.0.0.0:8080"
	}
	return cfg, nil
}

func parseDur(s string, def time.Duration) time.Duration {
	if d, err := time.ParseDuration(strings.TrimSpace(s)); err == nil && d > 0 {
		return d
	}
	return def
}

func defaultJobs() int {
	n := 4
	if c := runtime.NumCPU(); c > 0 && c < n {
		n = c
	}
	if n < 1 {
		n = 1
	}
	return n
}

func BaseURL(cfg *Config, source string) (string, bool) {
	switch source {
	case "openwrt":
		return strings.TrimRight(cfg.Upstream.OpenWrtBase, "/"), true
	case "immortalwrt":
		return strings.TrimRight(cfg.Upstream.ImmortalWrtBase, "/"), true
	}
	return "", false
}

// EnsureDirs 确保固定目录存在且可写。
func EnsureDirs() error {
	for _, d := range []string{RootDir, ImagesDir, filepath.Join(RootDir, ".cache")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("创建目录 %s 失败: %w", d, err)
		}
	}
	return nil
}
