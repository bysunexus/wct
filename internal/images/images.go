package images

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"wct/internal/model"
)

var imageNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+~-]*$`)

// EnsureDir 确保产物目录存在。
func EnsureDir(dir string) error {
	return os.MkdirAll(dir, 0o755)
}

// ValidName 校验下载/清理时传入的文件名，禁止任何路径分隔符。
func ValidName(name string) bool {
	return imageNameRe.MatchString(name) && name != "." && name != ".."
}

// List 列出 dir 下的普通文件，按修改时间降序、文件名升序。
func List(dir string) ([]model.ImageEntry, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return []model.ImageEntry{}, nil
		}
		return nil, err
	}
	out := make([]model.ImageEntry, 0, len(ents))
	for _, ent := range ents {
		if !ent.Type().IsRegular() {
			continue
		}
		name := ent.Name()
		if !ValidName(name) {
			continue
		}
		info, ierr := ent.Info()
		if ierr != nil {
			continue
		}
		out = append(out, model.ImageEntry{
			Name:    name,
			Size:    info.Size(),
			ModTime: info.ModTime().Format(time.RFC3339),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ModTime != out[j].ModTime {
			return out[i].ModTime > out[j].ModTime
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// Resolve 返回待下载文件的绝对路径；仅接受纯文件名且必须是普通文件。
func Resolve(dir, name string) (string, error) {
	if !ValidName(name) {
		return "", model.ErrBadRequest("非法的文件名：%q", name)
	}
	p := filepath.Join(dir, name)
	info, err := os.Lstat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return "", model.ErrNotFound("IMAGE_NOT_FOUND", "文件 %s 不存在", name)
		}
		return "", model.ErrInternal("读取文件信息失败：%v", err)
	}
	if !info.Mode().IsRegular() {
		return "", model.ErrNotFound("IMAGE_NOT_FOUND", "文件 %s 不是普通文件", name)
	}
	return p, nil
}

// Clean 删除 dir 下的全部文件（不跟随符号链接、不删除子目录），返回删除数量。
func Clean(dir string) (int, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	removed := 0
	for _, ent := range ents {
		if ent.IsDir() {
			continue
		}
		if err := os.Remove(filepath.Join(dir, ent.Name())); err != nil && !os.IsNotExist(err) {
			return removed, err
		}
		removed++
	}
	return removed, nil
}
