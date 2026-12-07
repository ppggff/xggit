package gitread

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// SSHTransport owns only its private local control sockets. It neither edits
// ~/.ssh nor installs files on the remote host. Bind and Close run on the UI
// thread; bound config values are immutable and safe for background reads.
type SSHTransport struct {
	ctx         context.Context
	cancel      context.CancelFunc
	closed      atomic.Bool
	directory   string
	configs     map[string]SSHConfig
	filesMu     sync.Mutex
	filesStates map[string]*nativeFileState
}

func (t *SSHTransport) fileState(cfg SSHConfig) *nativeFileState {
	t.filesMu.Lock()
	defer t.filesMu.Unlock()
	if t.filesStates == nil {
		t.filesStates = map[string]*nativeFileState{}
	}
	key := cfg.ID() + "\x00" + cfg.client + "\x00" + cfg.sftpSubsystem
	if state := t.filesStates[key]; state != nil {
		return state
	}
	state := &nativeFileState{}
	t.filesStates[key] = state
	return state
}

func NewSSHTransport() (*SSHTransport, error) {
	ctx, cancel := context.WithCancel(context.Background())
	t := &SSHTransport{ctx: ctx, cancel: cancel, configs: map[string]SSHConfig{}}
	if runtime.GOOS == "windows" {
		return t, nil
	}
	base := os.TempDir()
	if runtime.GOOS == "darwin" {
		base = "/tmp"
	} // Unix socket paths have a small length limit.
	dir, err := os.MkdirTemp(base, "xggit-ssh-")
	if err != nil {
		cancel()
		return nil, err
	}
	t.directory = dir
	return t, nil
}
func (t *SSHTransport) Bind(cfg SSHConfig) (SSHConfig, error) {
	if t.closed.Load() {
		return cfg, context.Canceled
	}
	if t.ctx == nil {
		t.ctx, t.cancel = context.WithCancel(context.Background())
	}
	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	cfg.transport = t
	if t.directory == "" {
		cfg.control = ""
		return cfg, nil
	}
	hash := sha256.Sum256([]byte(cfg.ID()))
	cfg.control = filepath.Join(t.directory, hex.EncodeToString(hash[:8]))
	t.configs[cfg.ID()] = cfg
	return cfg, nil
}
func (t *SSHTransport) Close() {
	if t == nil {
		return
	}
	t.closed.Store(true)
	if t.cancel != nil {
		t.cancel()
	}
	if t.directory == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var group sync.WaitGroup
	for _, cfg := range t.configs {
		group.Add(1)
		go func(cfg SSHConfig) {
			defer group.Done()
			client := cfg.client
			if client == "" {
				client = "ssh"
			}
			args := []string{"-T", "-o", "BatchMode=yes", "-S", cfg.control, "-O", "exit"}
			if cfg.User != "" {
				args = append(args, "-l", cfg.User)
			}
			if cfg.Port > 0 {
				args = append(args, "-p", strconv.Itoa(cfg.Port))
			}
			cmd := exec.CommandContext(ctx, client, append(args, "--", cfg.Host)...)
			cmd.WaitDelay = 250 * time.Millisecond
			_ = cmd.Run()
		}(cfg)
	}
	group.Wait()
	_ = os.RemoveAll(t.directory)
	t.directory = ""
	t.configs = nil
}

func (t *SSHTransport) commandContext(parent context.Context) context.Context {
	ctx, cancel := context.WithCancel(t.ctx)
	stop := context.AfterFunc(parent, cancel)
	if parent.Err() != nil {
		cancel()
	}
	context.AfterFunc(ctx, func() { stop() })
	return ctx
}
