package builder

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// repairImageBuilderHostTools 修复上游 ImageBuilder 压缩包中指向构建容器的失效符号链接。
// 部分 SNAPSHOT 归档里的 staging_dir/host/bin/gcc、g++ 指向 /builder/.../ccache_*.sh，
// 解压到本机后目标不存在，导致 make 前置检查重建 mkhash 时失败。
// gcc/g++ 改指向宿主机编译器，其余指向 /builder/ 的失效链接（如 xxd、ldconfig）删除，
// 由 ImageBuilder 的 Makefile 自行重新生成。
func repairImageBuilderHostTools(workDir string) error {
	binDir := filepath.Join(workDir, "staging_dir", "host", "bin")
	ents, err := os.ReadDir(binDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	for _, ent := range ents {
		if ent.Type()&os.ModeSymlink == 0 {
			continue
		}
		name := ent.Name()
		full := filepath.Join(binDir, name)
		target, err := os.Readlink(full)
		if err != nil {
			continue
		}
		if _, err := os.Stat(full); err == nil {
			continue // 链接有效
		}
		if !strings.HasPrefix(target, "/builder/") {
			continue
		}
		hostTool := ""
		switch name {
		case "gcc":
			hostTool = "gcc"
		case "g++":
			hostTool = "g++"
		}
		if hostTool != "" {
			if hostPath, lerr := exec.LookPath(hostTool); lerr == nil {
				_ = os.Remove(full)
				if serr := os.Symlink(hostPath, full); serr != nil {
					return serr
				}
				continue
			}
		}
		_ = os.Remove(full)
	}
	return nil
}
