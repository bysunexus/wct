package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"go.uber.org/zap"

	"wct/internal/model"
)

// Entry 是内存中的一个会话及其运行时状态。访问 S 前必须持有 mu。
type Entry struct {
	mu              sync.Mutex
	S               *model.Session
	Bus             *Bus
	Preparing       bool
	PrepareError    string
	PrepareCode     string
	WorkspaceReused bool

	// 构建运行时（仅在持有 mu 时访问；nil 表示未在构建）
	BuildCmd     interface{} // *exec.Cmd，由 builder 包断言
	Building     bool
	BuildLogPath string
	BuildSeq     int64
}

func (e *Entry) Lock()   { e.mu.Lock() }
func (e *Entry) Unlock() { e.mu.Unlock() }

func (e *Entry) View() *model.SessionView {
	return e.S.View(e.Preparing, e.PrepareError)
}

// Save 持久化会话到 {workDir}/.wct/session.json（0600）。调用方需持有锁或确保无并发写。
func (e *Entry) Save() error {
	if e.S == nil || e.S.WorkDir == "" {
		return nil
	}
	e.S.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	dir := filepath.Join(e.S.WorkDir, ".wct")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(e.S, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(filepath.Join(dir, "session.json"), b, 0o600)
}

// WriteFileAtomic 写临时文件后 rename，并设置权限。
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	_ = os.Chmod(tmp, perm)
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

type Manager struct {
	mu       sync.RWMutex
	sessions map[string]*Entry
	log      *zap.Logger
}

func NewManager(log *zap.Logger) *Manager {
	return &Manager{sessions: map[string]*Entry{}, log: log}
}

func (m *Manager) Add(e *Entry) {
	m.mu.Lock()
	m.sessions[e.S.ID] = e
	m.mu.Unlock()
}

func (m *Manager) Get(id string) (*Entry, bool) {
	m.mu.RLock()
	e, ok := m.sessions[id]
	m.mu.RUnlock()
	return e, ok
}

func (m *Manager) Remove(id string) {
	m.mu.Lock()
	delete(m.sessions, id)
	m.mu.Unlock()
}

// All 返回当前内存中所有会话（顺序不保证）。
func (m *Manager) All() []*Entry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Entry, 0, len(m.sessions))
	for _, e := range m.sessions {
		out = append(out, e)
	}
	return out
}
