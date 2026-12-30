// Package webui 将构建好的前端静态资源（web/dist）嵌入二进制。
package webui

import (
	"embed"
	"io/fs"
)

// dist 由 `make web` 写入；仓库中保留 placeholder.txt 以保证未构建前端时也能编译。
//
//go:embed dist
//go:embed dist/*
var dist embed.FS

// Dist 返回以 dist 为根的只读文件系统。
func Dist() (fs.FS, error) {
	return fs.Sub(dist, "dist")
}
