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

func New(r *gitread.Repo, binding *gitread.Binding, revision, document string, renderer *previewrender.Renderer) (*Lifetime, error) {
	scope, err := read.New(r, binding, revision, document, renderer)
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
