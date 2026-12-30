package builder

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"wct/internal/model"
	"wct/internal/upstream"
)

// NewSessionID 生成 "s_yyyyMMdd_xxxxxxxx" 形式的会话 ID。
func NewSessionID() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("s_%s_%s", time.Now().Format("20060102"), hex.EncodeToString(b))
}

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// runMakeInfo 在 workDir 执行 `make info` 并解析（超时 60 秒）。
func (s *Service) runMakeInfo(ctx context.Context, workDir string) (*MakeInfo, error) {
	cctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	// 预建 tmp 目录，避免 make 输出 TMPDIR 告警。
	_ = os.MkdirAll(workDir+"/tmp", 0o755)
	cmd := exec.CommandContext(cctx, "make", "info")
	cmd.Dir = workDir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// 限制输出大小，防止异常 Makefile 占满内存（make info 正常几十 KB）。
	cmd.Stdout = &limitedBuffer{buf: &stdout, limit: 32 << 20}
	cmd.Stderr = &limitedBuffer{buf: &stderr, limit: 1 << 20}
	if err := cmd.Run(); err != nil {
		msg := tailString(stderr.String(), 400)
		return nil, model.NewError(500, "MAKE_INFO_FAILED", "执行 make info 失败：%v %s", err, msg)
	}
	mi := ParseMakeInfo(stdout.String())
	if mi.Target == "" && len(mi.Profiles) == 0 {
		return nil, model.NewError(500, "MAKE_INFO_FAILED", "无法解析 make info 输出：%s", tailString(stderr.String(), 300))
	}
	return mi, nil
}

type limitedBuffer struct {
	buf   *bytes.Buffer
	limit int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if l.buf.Len() >= l.limit {
		return len(p), nil
	}
	rem := l.limit - l.buf.Len()
	if len(p) > rem {
		l.buf.Write(p[:rem])
		return len(p), nil
	}
	return l.buf.Write(p)
}

func tailString(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

var _ = upstream.SnapshotVersion
