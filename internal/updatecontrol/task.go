package updatecontrol

import (
	"xggit/internal/selfupdate"
	"xggit/internal/updateexec"
)

// Backend identifies one update executor. Replacing it invalidates its tasks
// even when the replacement returns the same capabilities.
type Backend interface {
	UpdateChecker() updateexec.Checker
	RecoveryRevealer() updateexec.Revealer
}

// Facts are the live application facts a task is bound to. Job describes the
// slot that task uses.
type Facts interface {
	Closing() bool
	ProjectionToken() string
	Manager() *selfupdate.Manager
	Job() (generation uint64, busy bool)
}

// BackendFacts add the executor for tasks that call it directly.
type BackendFacts interface {
	Facts
	Backend() Backend
}

// Run is the admitted command's own task, with F recorded in its receipts and
// R returned as its data. Commit runs apply only while the original target is
// still current.
type Run[F, R any] interface {
	Live() bool
	Commit(kind string, before, after F, apply func()) error
	Report(R)
	Fail(code, message string)
}

// binding ties a task to the manager and generation it was prepared for.
type binding struct {
	manager     *selfupdate.Manager
	scope       selfupdate.Scope
	beforeToken string
	generation  uint64
	started     bool
}

func bind(h Facts) (binding, error) {
	manager := h.Manager()
	scope, err := manager.Capture()
	if err != nil {
		return binding{}, err
	}
	generation, _ := h.Job()
	return binding{manager: manager, scope: scope, beforeToken: h.ProjectionToken(), generation: generation + 1}, nil
}

// valid takes whether the task is the controller's current one, which only
// matters after it has started.
func (b *binding) valid(h Facts, current bool) bool {
	if h.Closing() || b.manager == nil || h.Manager() != b.manager || !b.scope.Current() {
		return false
	}
	generation, busy := h.Job()
	if !b.started {
		return !busy && h.ProjectionToken() == b.beforeToken && generation+1 == b.generation
	}
	return current && generation == b.generation
}

func (b *binding) owns(generation uint64) bool { return b.started && b.generation == generation }

func (b *binding) release() {
	b.manager = nil
	b.scope = selfupdate.Scope{}
}
