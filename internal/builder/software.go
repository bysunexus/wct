package builder

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"wct/internal/catalog"
	"wct/internal/model"
	"wct/internal/pkgmgr"
	"wct/internal/session"
)

func (s *Service) SoftwareView(e *session.Entry) model.SoftwareView {
	e.Lock()
	defer e.Unlock()
	return softwareViewLocked(e.S)
}

func softwareViewLocked(sess *model.Session) model.SoftwareView {
	return model.SoftwareView{
		Preinstalled:  sess.Preinstalled(),
		ProfileExcl:   append([]string{}, sess.ProfileExcludes...),
		Added:         append([]string{}, sess.Software.Added...),
		Removed:       append([]string{}, sess.Software.Removed...),
		Custom:        append([]model.CustomPackage{}, sess.Software.Custom...),
		PackagesParam: sess.PackagesParam(),
	}
}

// UpdateSoftware 校验并保存已选软件（FR-3.5）。
func (s *Service) UpdateSoftware(e *session.Entry, added, removed []string) (model.SoftwareView, error) {
	e.Lock()
	defer e.Unlock()
	sess := e.S
	if sess.WorkDir == "" {
		return model.SoftwareView{}, model.ErrConflict("SESSION_NOT_READY", "会话尚未准备完成")
	}
	pre := sess.Preinstalled()
	preSet := map[string]bool{}
	for _, p := range pre {
		preSet[p] = true
	}
	cleanAdded := []string{}
	seenAdd := map[string]bool{}
	for _, a := range added {
		a = strings.TrimSpace(a)
		if !catalog.ValidPackageName(a) {
			return model.SoftwareView{}, model.ErrBadRequest("非法的软件包名：%q", a)
		}
		if preSet[a] {
			return model.SoftwareView{}, model.ErrBadRequest("软件 %s 已预装，无需添加到已选列表", a)
		}
		if seenAdd[a] {
			continue
		}
		seenAdd[a] = true
		cleanAdded = append(cleanAdded, a)
	}
	remSet := map[string]bool{}
	for _, r := range removed {
		r = strings.TrimSpace(r)
		if !catalog.ValidPackageName(r) {
			return model.SoftwareView{}, model.ErrBadRequest("非法的软件包名：%q", r)
		}
		if !preSet[r] {
			return model.SoftwareView{}, model.ErrBadRequest("软件 %s 不是预装软件，不能加入剔除列表", r)
		}
		remSet[r] = true
	}
	// removed 按预装顺序输出，与 PACKAGES 中剔除项顺序一致
	cleanRemoved := []string{}
	for _, p := range pre {
		if remSet[p] {
			cleanRemoved = append(cleanRemoved, p)
		}
	}
	sess.Software.Added = cleanAdded
	sess.Software.Removed = cleanRemoved
	if sess.MaxStep < 3 {
		sess.MaxStep = 3
	}
	if err := e.Save(); err != nil {
		return model.SoftwareView{}, model.ErrInternal("保存会话失败：%v", err)
	}
	return softwareViewLocked(sess), nil
}

// AllowedPackageExt 返回当前代际允许的自定义包扩展名。
func AllowedPackageExt(generation string) string {
	if generation == "24.10" {
		return ".ipk"
	}
	return ".apk"
}

// UploadPackage 保存并解析自定义 apk/ipk 包。
func (s *Service) UploadPackage(ctx context.Context, e *session.Entry, filename string, r io.Reader, size int64) (model.CustomPackage, error) {
	e.Lock()
	workDir := e.S.WorkDir
	generation := e.S.Generation
	e.Unlock()
	if workDir == "" {
		return model.CustomPackage{}, model.ErrConflict("SESSION_NOT_READY", "会话尚未准备完成")
	}
	base := filepath.Base(strings.ReplaceAll(filename, "\\", "/"))
	if !catalog.FileNameRe.MatchString(base) || base == "." || base == ".." {
		return model.CustomPackage{}, model.ErrBadRequest("文件名不合法：仅允许字母、数字及 . _ + ~ -，且不能包含路径")
	}
	wantExt := AllowedPackageExt(generation)
	if !strings.HasSuffix(strings.ToLower(base), wantExt) {
		return model.CustomPackage{}, model.NewError(422, "UNSUPPORTED_PACKAGE_TYPE",
			"当前固件为 %s 代（%s），仅支持上传 %s 软件包，已拒绝：%s", generation, packageFormatName(generation), wantExt, base).
			WithDetails(map[string]any{"expect": wantExt, "fileName": base})
	}
	maxBytes := int64(s.Cfg.Limits.MaxPackageMB) << 20
	if size > maxBytes {
		return model.CustomPackage{}, model.NewError(422, "ARCHIVE_TOO_LARGE", "软件包超过大小限制（%d MB）", s.Cfg.Limits.MaxPackageMB)
	}
	pkgDir := filepath.Join(workDir, "packages")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		return model.CustomPackage{}, model.ErrInternal("创建 packages 目录失败：%v", err)
	}
	finalPath := filepath.Join(pkgDir, base)
	partPath := filepath.Join(pkgDir, "."+base+".part")
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return model.CustomPackage{}, model.ErrInternal("写入软件包失败：%v", err)
	}
	written, cerr := io.Copy(f, io.LimitReader(r, maxBytes+1))
	closeErr := f.Close()
	if cerr != nil || closeErr != nil {
		_ = os.Remove(partPath)
		return model.CustomPackage{}, model.ErrInternal("保存软件包失败：%v", firstErr(cerr, closeErr))
	}
	if written > maxBytes {
		_ = os.Remove(partPath)
		return model.CustomPackage{}, model.NewError(422, "ARCHIVE_TOO_LARGE", "软件包超过大小限制（%d MB）", s.Cfg.Limits.MaxPackageMB)
	}
	if written == 0 {
		_ = os.Remove(partPath)
		return model.CustomPackage{}, model.ErrBadRequest("上传的软件包为空")
	}
	if err := os.Rename(partPath, finalPath); err != nil {
		_ = os.Remove(partPath)
		return model.CustomPackage{}, model.ErrInternal("保存软件包失败：%v", err)
	}
	var pkgName string
	var perr error
	if strings.HasSuffix(strings.ToLower(base), ".apk") {
		pkgName, perr = pkgmgr.NameFromAPK(ctx, workDir, finalPath)
	} else {
		pkgName, perr = pkgmgr.NameFromIPK(finalPath)
	}
	if perr != nil {
		_ = os.Remove(finalPath)
		return model.CustomPackage{}, toModelError(perr)
	}
	if !catalog.ValidPackageName(pkgName) {
		_ = os.Remove(finalPath)
		return model.CustomPackage{}, model.NewError(422, "PACKAGE_PARSE_FAILED", "解析出的包名不合法：%q", pkgName)
	}

	e.Lock()
	defer e.Unlock()
	sess := e.S
	// 同名包：替换记录并移除旧文件（若文件名不同）
	out := make([]model.CustomPackage, 0, len(sess.Software.Custom)+1)
	replaced := false
	for _, c := range sess.Software.Custom {
		if c.Package == pkgName {
			if c.FileName != base {
				_ = os.Remove(filepath.Join(pkgDir, c.FileName))
			}
			out = append(out, model.CustomPackage{Package: pkgName, FileName: base, Size: written})
			replaced = true
			continue
		}
		// 同文件名不同包名：覆盖旧文件，移除旧记录
		if c.FileName == base {
			continue
		}
		out = append(out, c)
	}
	if !replaced {
		out = append(out, model.CustomPackage{Package: pkgName, FileName: base, Size: written})
	}
	sess.Software.Custom = out
	if sess.MaxStep < 3 {
		sess.MaxStep = 3
	}
	if err := e.Save(); err != nil {
		return model.CustomPackage{}, model.ErrInternal("保存会话失败：%v", err)
	}
	for _, c := range out {
		if c.FileName == base && c.Package == pkgName {
			return c, nil
		}
	}
	return model.CustomPackage{Package: pkgName, FileName: base, Size: written}, nil
}

func packageFormatName(generation string) string {
	if generation == "24.10" {
		return "ipk"
	}
	return "apk"
}

// DeletePackage 删除自定义包文件并从会话记录中移除。
func (s *Service) DeletePackage(e *session.Entry, pkg string) (model.SoftwareView, error) {
	e.Lock()
	defer e.Unlock()
	sess := e.S
	if sess.WorkDir == "" {
		return model.SoftwareView{}, model.ErrConflict("SESSION_NOT_READY", "会话尚未准备完成")
	}
	found := -1
	for i, c := range sess.Software.Custom {
		if c.Package == pkg {
			found = i
			break
		}
	}
	if found < 0 {
		return model.SoftwareView{}, model.ErrNotFound("PACKAGE_NOT_FOUND", "自定义软件包 %s 不存在", pkg)
	}
	c := sess.Software.Custom[found]
	path := filepath.Join(sess.WorkDir, "packages", c.FileName)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return model.SoftwareView{}, model.ErrInternal("删除软件包文件失败：%v", err)
	}
	out := append([]model.CustomPackage{}, sess.Software.Custom[:found]...)
	out = append(out, sess.Software.Custom[found+1:]...)
	sess.Software.Custom = out
	if err := e.Save(); err != nil {
		return model.SoftwareView{}, model.ErrInternal("保存会话失败：%v", err)
	}
	return softwareViewLocked(sess), nil
}

func firstErr(a, b error) error {
	if a != nil {
		return a
	}
	if b != nil {
		return b
	}
	return fmt.Errorf("未知错误")
}
