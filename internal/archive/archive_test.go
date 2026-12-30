package archive

import (
	"archive/tar"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func makeTar(t *testing.T, path string, entries []struct {
	name, body, link string
	typ              byte
}) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tw := tar.NewWriter(f)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: 0o644, Linkname: e.link}
		if e.typ == tar.TypeReg {
			h.Size = int64(len(e.body))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if e.typ == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestExtractSkipsAbsoluteSymlinkWhenConfigured(t *testing.T) {
	dir := t.TempDir()
	tarPath := filepath.Join(dir, "backup.tar.gz")
	entries := []struct {
		name, body, link string
		typ              byte
	}{
		{name: "etc/collectd.conf", typ: tar.TypeSymlink, link: "/var/etc/collectd.conf"},
		{name: "etc/config/collectd", typ: tar.TypeReg, body: "config globals\n"},
		{name: "etc/rel-link", typ: tar.TypeSymlink, link: "config/collectd"},
	}
	makeTar(t, tarPath, entries)
	// makeTar 写出的是未压缩 tar，这里改名为 .tar 以匹配实际内容
	tarPath = filepath.Join(dir, "backup.tar")
	_ = os.Rename(filepath.Join(dir, "backup.tar.gz"), tarPath)

	dest := filepath.Join(dir, "files")
	got, err := Extract(tarPath, "tar", dest, Options{SkipUnsafeSymlinks: true})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dest, "etc/collectd.conf")); !os.IsNotExist(err) {
		t.Fatalf("absolute symlink should be skipped, lstat err=%v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dest, "etc/config/collectd")); err != nil || string(b) != "config globals\n" {
		t.Fatalf("regular file not extracted correctly: %v %q", err, b)
	}
	if fi, err := os.Lstat(filepath.Join(dest, "etc/rel-link")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("safe relative symlink should be kept, err=%v", err)
	}
	sawCollectd := false
	for _, e := range got {
		if e.Path == "etc/collectd.conf" {
			sawCollectd = true
		}
	}
	if sawCollectd {
		t.Fatalf("skipped symlink should not appear in entry list")
	}

	// 默认行为不变：不开启 skip 时仍然报错
	dest2 := filepath.Join(dir, "files2")
	if _, err := Extract(tarPath, "tar", dest2, Options{}); err == nil {
		t.Fatalf("expected error for absolute symlink without SkipUnsafeSymlinks")
	}
}

func TestExtractSkipsOutOfBoundsSymlinkWhenConfigured(t *testing.T) {
	dir := t.TempDir()
	tarPath := filepath.Join(dir, "backup.tar")
	makeTar(t, tarPath, []struct {
		name, body, link string
		typ              byte
	}{
		{name: "etc/escape", typ: tar.TypeSymlink, link: "../../../etc/passwd"},
	})
	if _, err := Extract(tarPath, "tar", filepath.Join(dir, "files"), Options{SkipUnsafeSymlinks: true}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "files/etc/escape")); !os.IsNotExist(err) {
		t.Fatalf("out-of-bounds symlink should be skipped, err=%v", err)
	}
}

func TestExtractPreservesModTime(t *testing.T) {
	dir := t.TempDir()
	tarPath := filepath.Join(dir, "times.tar")
	f, err := os.Create(tarPath)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(f)
	mt := time.Date(2026, 12, 29, 13, 58, 30, 0, time.UTC)
	hdr := &tar.Header{Name: "scripts/mkhash.c", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4, ModTime: mt}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("abc\n")); err != nil {
		t.Fatal(err)
	}
	hdr2 := &tar.Header{Name: "bin/mkhash", Typeflag: tar.TypeReg, Mode: 0o755, Size: 4, ModTime: mt}
	if err := tw.WriteHeader(hdr2); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte("def\n")); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()

	dest := filepath.Join(dir, "out")
	if _, err := Extract(tarPath, "tar", dest, Options{}); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"scripts/mkhash.c", "bin/mkhash"} {
		fi, err := os.Stat(filepath.Join(dest, rel))
		if err != nil {
			t.Fatal(err)
		}
		if !fi.ModTime().Equal(mt) {
			t.Fatalf("%s mtime = %v, want %v", rel, fi.ModTime(), mt)
		}
	}
}
