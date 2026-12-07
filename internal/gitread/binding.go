package gitread

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sync/atomic"
)

// Binding owns an immutable runtime snapshot. Executor remains the compatibility
// configuration value; no runner or process handle is serialized in it.
type Binding struct {
	executor Executor
	runner   gitRunner
	info     BindingInfo
	files    repositoryFiles
	paths    targetPaths
}

type BindingInfo struct {
	Backend         string         `json:"backend"`
	ConfigurationID string         `json:"configurationId"`
	Generation      uint64         `json:"generation"`
	Files           FileAccessInfo `json:"files"`
}

var bindingGeneration atomic.Uint64
var defaultBinding *Binding

func init() { defaultBinding = NewBinding(Executor{}) }

func NewBinding(executor Executor) *Binding {
	backend := "local"
	if executor.SSH.Host != "" {
		backend = "ssh-helper"
	}
	data, _ := json.Marshal(executor)
	digest := sha256.Sum256(data)
	b := &Binding{executor: executor, runner: processGitRunner{executor: executor}, info: BindingInfo{Backend: backend, ConfigurationID: fmt.Sprintf("%x", digest[:16]), Generation: bindingGeneration.Add(1)}, files: localFiles{}}
	if executor.SSH.Host != "" {
		b.files = helperFiles{}
		b.paths = targetPaths{remote: true}
		if executor.SSH.Adapter == "ssh-native" {
			b.runner = processGitRunner{executor: executor, direct: true}
			b.info.Backend = "ssh-native"
			b.files = newNativeFiles(executor.SSH)
		}
	}
	return b
}
func (b *Binding) Executor() Executor { return b.executor }
func (b *Binding) Info() BindingInfo {
	info := b.info
	if files, ok := b.files.(interface{ Info() FileAccessInfo }); ok {
		info.Files = files.Info()
	} else if b.executor.SSH.Host != "" {
		info.Files = FileAccessInfo{Backend: "python-helper", Scope: "directory-handles"}
	} else {
		info.Files = FileAccessInfo{Backend: "local", Scope: "directory-handles"}
	}
	return info
}

func WithBinding(ctx context.Context, binding *Binding) context.Context {
	if binding == nil {
		binding = defaultBinding
	}
	return context.WithValue(ctx, executorKey{}, binding)
}
func BindingFromContext(ctx context.Context) *Binding {
	if value, ok := ctx.Value(executorKey{}).(*Binding); ok && value != nil {
		return value
	}
	return defaultBinding
}

// BindingFactory is application-owned and called serially by its owner. It
// assembles matching execution/transport adapters; tasks use immutable bindings.
// Closing a task does not close the shared transport.
type BindingFactory struct {
	transport *SSHTransport
	closed    bool
}

func NewBindingFactory(transport *SSHTransport) *BindingFactory {
	return &BindingFactory{transport: transport}
}
func (f *BindingFactory) Bind(executor Executor) (*Binding, error) {
	if f.closed {
		return nil, context.Canceled
	}
	if executor.SSH.Host != "" {
		if f.transport == nil {
			transport, err := NewSSHTransport()
			if err != nil {
				return nil, err
			}
			f.transport = transport
		}
		cfg, err := f.transport.Bind(executor.SSH)
		if err != nil {
			return nil, err
		}
		executor.SSH = cfg
	}
	return NewBinding(executor), nil
}
func (f *BindingFactory) Transport() *SSHTransport { return f.transport }
func (f *BindingFactory) Close() {
	if f != nil {
		f.closed = true
		f.transport.Close()
	}
}
