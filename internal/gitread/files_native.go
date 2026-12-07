package gitread

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type FileAccessInfo struct {
	Backend        string `json:"backend"`
	FallbackReason string `json:"fallbackReason,omitempty"`
	Scope          string `json:"scope"`
}
type nativeFileState struct {
	mu              sync.RWMutex
	backend, reason string
}

func (s *nativeFileState) info() FileAccessInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	backend := s.backend
	if backend == "" {
		backend = "unknown"
	}
	return FileAccessInfo{Backend: backend, FallbackReason: s.reason, Scope: "client-path-checks"}
}
func (s *nativeFileState) set(backend, reason string) {
	s.mu.Lock()
	s.backend, s.reason = backend, reason
	s.mu.Unlock()
}

type nativeFiles struct {
	cfg           SSHConfig
	state         *nativeFileState
	observed      *nativeFileState
	toolsSelected atomic.Bool
}

func newNativeFiles(cfg SSHConfig) *nativeFiles {
	state := &nativeFileState{}
	observed := state
	if cfg.transport != nil {
		observed = cfg.transport.fileState(cfg)
	}
	return &nativeFiles{cfg: cfg, state: state, observed: observed}
}
func (f *nativeFiles) Info() FileAccessInfo             { return f.state.info() }
func (f *nativeFiles) LastObservedInfo() FileAccessInfo { return f.observed.info() }
func (f *nativeFiles) observe(backend, reason string) {
	f.state.set(backend, reason)
	if f.observed != f.state {
		f.observed.set(backend, reason)
	}
}

var errSFTPUnavailable = errors.New("SFTP subsystem unavailable")

func (f *nativeFiles) query(parent context.Context, root repositoryRoot, op, name string, limit int) ([]byte, error) {
	if err := validateRootName(root, name); err != nil {
		return nil, err
	}
	if !path.IsAbs(root.path) {
		return nil, errors.New("远端文件根必须为绝对路径")
	}
	if limit < 0 || limit > MaxOutput {
		return nil, ErrLimit
	}
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !f.toolsSelected.Load() {
		raw, err := f.sftpQuery(ctx, root, op, name, limit)
		if !errors.Is(err, errSFTPUnavailable) {
			return raw, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		f.observe("ssh-tools", "SFTP 服务不可用或协议不兼容，使用 SSH 系统工具")
		f.toolsSelected.Store(true)
	}
	f.observe("ssh-tools", "SFTP 服务不可用或协议不兼容，使用 SSH 系统工具")
	return f.toolsQuery(ctx, root, op, name, limit)
}
func (f *nativeFiles) Read(ctx context.Context, root repositoryRoot, name string, limit int) ([]byte, error) {
	return f.query(ctx, root, "read", name, limit)
}
func (f *nativeFiles) Size(ctx context.Context, root repositoryRoot, name string) (int64, error) {
	raw, err := f.query(ctx, root, "size", name, 4096)
	if err != nil {
		return 0, err
	}
	size, err := strconv.ParseInt(string(raw), 10, 64)
	if err != nil || size < 0 {
		return 0, errors.New("无效文件大小")
	}
	return size, nil
}
func (f *nativeFiles) SubmodulePath(ctx context.Context, root repositoryRoot, name string) (string, error) {
	raw, err := f.query(ctx, root, "submodule", name, 4096)
	if err != nil {
		return "", err
	}
	got := string(raw)
	if !path.IsAbs(got) || path.Clean(got) != got || got != path.Join(root.path, name) {
		return "", fmt.Errorf("无效子模块路径响应")
	}
	return got, nil
}
func nativeFileError(ctx context.Context, cfg SSHConfig, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if cfg.transport != nil && cfg.transport.closed.Load() {
		return context.Canceled
	}
	if errors.Is(err, os.ErrNotExist) {
		return os.ErrNotExist
	}
	if errors.Is(err, os.ErrPermission) {
		return os.ErrPermission
	}
	return err
}
func sftpUnavailableMessage(stderr string) bool {
	// OpenSSH's client-side subsystem rejection, not a generic 255/EOF/network
	// error. Do not downgrade on a path error or an unclassified handshake error.
	for _, line := range strings.Split(stderr, "\n") {
		if strings.HasPrefix(line, "subsystem request failed on channel ") {
			return true
		}
	}
	return false
}

// SizeLimitError retains preflight size without transferring an oversized body.
// Existing Read callers still classify it with errors.Is(ErrLimit).
type fileReadSizeLimit struct{ size int64 }

func (e *fileReadSizeLimit) Error() string { return ErrLimit.Error() }
func (e *fileReadSizeLimit) Unwrap() error { return ErrLimit }
func (f *nativeFiles) ReadWithSize(ctx context.Context, root repositoryRoot, name string, limit int) ([]byte, int64, error) {
	data, err := f.Read(ctx, root, name, limit)
	if err == nil {
		return data, int64(len(data)), nil
	}
	var sized *fileReadSizeLimit
	if errors.As(err, &sized) {
		return nil, sized.size, err
	}
	if errors.Is(err, ErrLimit) && f.toolsSelected.Load() {
		// Basic-tool fallback retains its existing error protocol. Only its
		// oversized case needs a separate metadata request, never a huge read.
		if size, e := f.Size(ctx, root, name); e == nil {
			return nil, size, err
		}
	}
	return nil, -1, err
}
