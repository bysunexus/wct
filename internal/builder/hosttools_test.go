package builder

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRepairImageBuilderHostTools(t *testing.T) {
	wd := t.TempDir()
	bin := filepath.Join(wd, "staging_dir", "host", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	// 失效的 /builder 链接
	if err := os.Symlink("/builder/main_x86_64/ccache_cc.sh", filepath.Join(bin, "gcc")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/builder/main_x86_64/ccache_cxx.sh", filepath.Join(bin, "g++")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/builder/shared-workdir/build/scripts/xxdi.pl", filepath.Join(bin, "xxd")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/usr/bin/true", filepath.Join(bin, "perl")); err != nil {
		t.Fatal(err)
	}

	if err := repairImageBuilderHostTools(wd); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"gcc", "g++"} {
		target, err := os.Readlink(filepath.Join(bin, name))
		if err != nil {
			t.Fatalf("%s should be a symlink: %v", name, err)
		}
		if target == "" || target == "/builder/main_x86_64/ccache_cc.sh" || target == "/builder/main_x86_64/ccache_cxx.sh" {
			t.Fatalf("%s not repaired: %s", name, target)
		}
		if _, err := os.Stat(filepath.Join(bin, name)); err != nil {
			t.Fatalf("%s target missing: %v", name, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(bin, "xxd")); !os.IsNotExist(err) {
		t.Fatalf("xxd dangling symlink should be removed, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(bin, "perl")); err != nil {
		t.Fatalf("valid absolute symlink should be kept: %v", err)
	}
}
