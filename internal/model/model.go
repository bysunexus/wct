package model

import "fmt"

// ---------- 错误模型 ----------

type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func (e *Error) Error() string { return e.Message }

func NewError(status int, code, format string, args ...any) *Error {
	return &Error{Status: status, Code: code, Message: fmt.Sprintf(format, args...)}
}

func (e *Error) WithDetails(d any) *Error {
	e.Details = d
	return e
}

func ErrBadRequest(format string, args ...any) *Error {
	return NewError(400, "INVALID_ARGUMENT", format, args...)
}
func ErrNotFound(code, format string, args ...any) *Error {
	return NewError(404, code, format, args...)
}
func ErrConflict(code, format string, args ...any) *Error {
	return NewError(409, code, format, args...)
}
func ErrUnprocessable(code, format string, args ...any) *Error {
	return NewError(422, code, format, args...)
}
func ErrBadGateway(format string, args ...any) *Error {
	return NewError(502, "UPSTREAM_ERROR", format, args...)
}
func ErrInternal(format string, args ...any) *Error {
	return NewError(500, "INTERNAL", format, args...)
}

// ---------- 上游数据 ----------

type VersionInfo struct {
	Version        string `json:"version"`
	Generation     string `json:"generation"`
	PackageManager string `json:"packageManager"`
	Latest         bool   `json:"latest"`
	OldStable      bool   `json:"oldstable"`
	Snapshot       bool   `json:"snapshot"`
}

type VersionsResponse struct {
	Source    string        `json:"source"`
	Name      string        `json:"name"`
	Latest    string        `json:"latest"`
	OldStable string        `json:"oldstable"`
	Versions  []VersionInfo `json:"versions"`
}

type ModelItem struct {
	Source  string `json:"source"`
	Version string `json:"version"`
	Target  string `json:"target"`
	ID      string `json:"id"`
	Title   string `json:"title"`
	Vendor  string `json:"vendor"`
	Model   string `json:"model"`
}

type ProfilesResponse struct {
	Source  string      `json:"source"`
	Version string      `json:"version"`
	Target  string      `json:"target"`
	Count   int         `json:"count"`
	Models  []ModelItem `json:"models"`
}

type ProfileDetail struct {
	Source          string   `json:"source"`
	Version         string   `json:"version"`
	Target          string   `json:"target"`
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Arch            string   `json:"arch"`
	Generation      string   `json:"generation"`
	DefaultPackages []string `json:"defaultPackages"`
	DevicePackages  []string `json:"devicePackages"`
	ImageBuilder    string   `json:"imageBuilder"`
	Snapshot        bool     `json:"snapshot"`
}

// ---------- 会话 ----------

type CustomSource struct {
	Generation string `json:"generation"`
	URL        string `json:"url"`
	KeyType    string `json:"keyType"` // url | content
	KeyValue   string `json:"keyValue"`
	Name       string `json:"name,omitempty"`
}

type Repositories struct {
	Presets []string       `json:"presets"`
	Custom  []CustomSource `json:"custom"`
}

type CustomPackage struct {
	Package  string `json:"package"`
	FileName string `json:"fileName"`
	Size     int64  `json:"size"`
}

type Software struct {
	Added   []string        `json:"added"`
	Removed []string        `json:"removed"`
	Custom  []CustomPackage `json:"custom"`
}

type WifiConfig struct {
	Enabled  bool   `json:"enabled"`
	SSID     string `json:"ssid"`
	Password string `json:"password"`
}

type LANConfig struct {
	Enabled bool   `json:"enabled"`
	IPAddr  string `json:"ipaddr"`
	Netmask string `json:"netmask"`
}

type PPPoEConfig struct {
	Enabled  bool   `json:"enabled"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// DefaultRootfsPartsize 固件大小（ROOTFS_PARTSIZE）默认值，单位 MiB。
const DefaultRootfsPartsize = 1024

type Config struct {
	RootPassword   string      `json:"rootPassword"`
	WiFi           WifiConfig  `json:"wifi"`
	LAN            LANConfig   `json:"lan"`
	PPPoE          PPPoEConfig `json:"pppoe"`
	RootfsPartsize int         `json:"rootfsPartsize"`
}

type BuildInfo struct {
	State      string   `json:"state"`
	ExitCode   *int     `json:"exitCode"`
	StartedAt  string   `json:"startedAt"`
	EndedAt    string   `json:"endedAt"`
	LogFile    string   `json:"logFile"`
	Copied     []string `json:"copied"`
	DurationMs int64    `json:"durationMs"`
}

type Session struct {
	ID              string       `json:"id"`
	Source          string       `json:"source"`
	Version         string       `json:"version"`
	Generation      string       `json:"generation"`
	Snapshot        bool         `json:"snapshot"`
	Target          string       `json:"target"`
	Profile         string       `json:"profile"`
	ProfileTitle    string       `json:"profileTitle"`
	WorkDir         string       `json:"workDir"`
	CRC32           string       `json:"crc32"`
	Arch            string       `json:"arch"`
	Revision        string       `json:"revision"`
	DefaultPackages []string     `json:"defaultPackages"`
	ProfilePackages []string     `json:"profilePackages"`
	ProfileExcludes []string     `json:"profileExcludes"`
	Repositories    Repositories `json:"repositories"`
	Software        Software     `json:"software"`
	Config          Config       `json:"config"`
	MaxStep         int          `json:"maxStep"`
	Build           BuildInfo    `json:"build"`
	CreatedAt       string       `json:"createdAt"`
	UpdatedAt       string       `json:"updatedAt"`
}

// Preinstalled 返回预装软件列表：默认包 + profile 设备包，去重保序，排除 - 开头的剔除 token。
func (s *Session) Preinstalled() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, list := range [][]string{s.DefaultPackages, s.ProfilePackages} {
		for _, p := range list {
			if p == "" || p[0] == '-' || seen[p] {
				continue
			}
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// PackagesParam 按 FR-3.5 合成 PACKAGES 增量参数（空格分隔）。
func (s *Session) PackagesParam() string {
	pre := s.Preinstalled()
	preSet := map[string]bool{}
	for _, p := range pre {
		preSet[p] = true
	}
	addedSet := map[string]bool{}
	parts := []string{}
	for _, a := range s.Software.Added {
		if a == "" || preSet[a] || addedSet[a] {
			continue
		}
		addedSet[a] = true
		parts = append(parts, a)
	}
	for _, c := range s.Software.Custom {
		if c.Package == "" || addedSet[c.Package] || preSet[c.Package] {
			continue
		}
		addedSet[c.Package] = true
		parts = append(parts, c.Package)
	}
	// profileExcludes 原样保留（已带 - 前缀），同时用于去重
	exclSet := map[string]bool{}
	for _, e := range s.ProfileExcludes {
		if e == "" || len(e) < 2 || e[0] != '-' {
			continue
		}
		if exclSet[e] {
			continue
		}
		exclSet[e] = true
		parts = append(parts, e)
	}
	removed := map[string]bool{}
	for _, r := range s.Software.Removed {
		removed[r] = true
	}
	for _, p := range pre {
		if removed[p] && !exclSet["-"+p] {
			exclSet["-"+p] = true
			parts = append(parts, "-"+p)
		}
	}
	res := ""
	for i, p := range parts {
		if i > 0 {
			res += " "
		}
		res += p
	}
	return res
}

type SessionView struct {
	*Session
	Preinstalled   []string `json:"preinstalled"`
	PackagesParam  string   `json:"packagesParam"`
	RepositoryFile string   `json:"repositoryFile"`
	Preparing      bool     `json:"preparing"`
	PrepareError   string   `json:"prepareError,omitempty"`
	FilesDir       string   `json:"filesDir"`
	BinDir         string   `json:"binDir"`
}

func (s *Session) View(preparing bool, prepareErr string) *SessionView {
	pf := s.PackagesParam()
	return &SessionView{
		Session:        s,
		Preinstalled:   s.Preinstalled(),
		PackagesParam:  pf,
		RepositoryFile: RepositoryFile(s.Generation),
		Preparing:      preparing,
		PrepareError:   prepareErr,
		FilesDir:       s.WorkDir + "/files",
		BinDir:         s.WorkDir + "/bin",
	}
}

func RepositoryFile(generation string) string {
	if generation == "24.10" {
		return "repositories.conf"
	}
	return "repositories"
}

// ---------- 其它 DTO ----------

type SoftwareView struct {
	Preinstalled  []string        `json:"preinstalled"`
	ProfileExcl   []string        `json:"profileExcludes"`
	Added         []string        `json:"added"`
	Removed       []string        `json:"removed"`
	Custom        []CustomPackage `json:"custom"`
	PackagesParam string          `json:"packagesParam"`
}

type RepositoriesResult struct {
	RepositoryFile string   `json:"repositoryFile"`
	Content        string   `json:"content"`
	Keys           []string `json:"keys"`
	Generation     string   `json:"generation"`
}

type FileEntry struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
	Mode string `json:"mode"`
	Type string `json:"type"` // file | dir | symlink
}

type ConfigView struct {
	Config Config      `json:"config"`
	Script string      `json:"script"`
	Files  []FileEntry `json:"files"`
	Total  int         `json:"total"`
}

type ImageEntry struct {
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime string `json:"modTime"`
}

type ImagesResponse struct {
	Dir   string       `json:"dir"`
	Files []ImageEntry `json:"files"`
}

type MetaResponse struct {
	Version        string   `json:"version"`
	RootDir        string   `json:"rootDir"`
	ImagesDir      string   `json:"imagesDir"`
	Generations    []string `json:"generations"`
	Limits         Limits   `json:"limits"`
	Snapshot       bool     `json:"snapshot"`
	DefaultJobs    int      `json:"defaultJobs"`
	MaxArchiveSize int64    `json:"maxArchiveMB"`
}

type Limits struct {
	MaxCustomSources   int `json:"maxCustomSources"`
	MaxPackageMB       int `json:"maxPackageMB"`
	MaxArchiveMB       int `json:"maxArchiveMB"`
	MaxArchiveEntries  int `json:"maxArchiveEntries"`
	MaxArchiveUncompMB int `json:"maxArchiveUncompressedMB"`
}
