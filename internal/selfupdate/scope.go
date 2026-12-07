package selfupdate

import (
	"context"
	"errors"
	"sync"
)

var ErrScopeChanged = errors.New("update manager ownership changed or closed")

// Metadata is a detached description, not authority to read or change an
// installation. Scope retains the exact live manager which admitted the work.
type Metadata struct {
	Target, StateDir, Identity, Version, Architecture string
	Generation                                        uint64
	Open                                              bool
}

type Scope struct {
	manager  *Manager
	metadata Metadata
}

func (m *Manager) metadataLocked() Metadata {
	return Metadata{Target: m.Target, StateDir: m.StateDir, Identity: m.Identity, Version: m.Version, Architecture: m.Architecture, Generation: m.generation, Open: m.lock != nil && m.targetLock != nil && m.lifetime != nil && m.lifetime.Err() == nil}
}

func (m *Manager) Metadata() Metadata {
	if m == nil {
		return Metadata{}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.metadataLocked()
}

func (m *Manager) Capture() (Scope, error) {
	if m == nil {
		return Scope{}, ErrScopeChanged
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	metadata := m.metadataLocked()
	if !metadata.Open {
		return Scope{}, ErrScopeChanged
	}
	return Scope{manager: m, metadata: metadata}, nil
}

func (s Scope) Metadata() Metadata { return s.metadata }
func (s Scope) Current() bool {
	return s.manager != nil && s.metadata.Open && s.manager.Metadata() == s.metadata
}

// Bind joins one admitted task to the original manager's lifetime. Closing and
// reopening the same paths cannot transfer its IO or result to the new owner.
func (s Scope) Bind(parent context.Context) (context.Context, context.CancelFunc, error) {
	if parent == nil || s.manager == nil {
		return nil, nil, ErrScopeChanged
	}
	if err := parent.Err(); err != nil {
		return nil, nil, err
	}
	m := s.manager
	m.mu.Lock()
	if !s.metadata.Open || m.metadataLocked() != s.metadata {
		m.mu.Unlock()
		return nil, nil, ErrScopeChanged
	}
	lifetime := m.lifetime
	m.activeScopes++
	m.mu.Unlock()
	ctx, cancel := context.WithCancel(parent)
	stop := context.AfterFunc(lifetime, cancel)
	var once sync.Once
	return ctx, func() {
		once.Do(func() {
			stop()
			cancel()
			m.mu.Lock()
			defer m.mu.Unlock()
			m.activeScopes--
			if m.activeScopes == 0 && lifetime.Err() != nil {
				m.closeLocksLocked()
			}
		})
	}, nil
}
