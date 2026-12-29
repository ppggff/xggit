// Package previewexec installs the derived-reading execution owner. UI packages
// depend on previewresource.Client and cannot import its internal executor.
package previewexec

import (
	"xggit/internal/gitread"
	"xggit/internal/previewexec/internal/read"
	"xggit/internal/previewrender"
	"xggit/internal/previewresource"
)

type Lifetime struct{ scope *read.Scope }

// Document identifies the accepted file. A notice with no source still
// receives a native Markdown view, without any resource execution service.
type Document struct {
	Revision, Path string
	HasSource      bool
}

func New(r *gitread.Repo, binding *gitread.Binding, doc Document, renderer *previewrender.Renderer) (*Lifetime, error) {
	if !doc.HasSource {
		return nil, nil
	}
	scope, err := read.New(r, binding, doc.Revision, doc.Path, renderer)
	if err != nil {
		return nil, err
	}
	return &Lifetime{scope: scope}, nil
}

func (l *Lifetime) Client() previewresource.Client {
	if l == nil || l.scope == nil {
		return previewresource.Client{}
	}
	return l.scope.Client()
}

func (l *Lifetime) Close() {
	if l != nil && l.scope != nil {
		l.scope.Close()
	}
}

// Start is called by the execution host after accepting the owning body. A
// prepared page rejected before publication never starts a resource worker.
func (l *Lifetime) Start() {
	if l != nil && l.scope != nil {
		l.scope.Start()
	}
}

func (l *Lifetime) ID() string {
	if l != nil && l.scope != nil {
		return l.scope.ID()
	}
	return ""
}

func (l *Lifetime) Done() <-chan struct{} {
	if l != nil && l.scope != nil {
		return l.scope.Done()
	}
	done := make(chan struct{})
	close(done)
	return done
}

// Mounted collects lifetimes actually present after an accepted installation.
// The same document may be reachable from a tab, worktree and navigation.
type Mounted map[*Lifetime]struct{}

func (live Mounted) Keep(l *Lifetime) {
	if l == nil {
		return
	}
	if _, ok := live[l]; !ok {
		live[l] = struct{}{}
		l.Start()
	}
}

// CloseRemoved must follow enumeration of all retained pages.
func (live Mounted) CloseRemoved(previous Mounted) {
	for l := range previous {
		if _, retained := live[l]; !retained {
			l.Close()
		}
	}
}
