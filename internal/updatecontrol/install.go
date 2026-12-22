package updatecontrol

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"xggit/internal/selfupdate"
)

const installTimeout = 5 * time.Minute

// InstallFact is both the receipt and the data of updates.install.
type InstallFact struct {
	CancelRequestID   string `json:"cancelRequestId,omitempty"`
	Target            string `json:"target"`
	CurrentVersion    string `json:"currentVersion"`
	Generation        uint64 `json:"generation"`
	Identity          string `json:"identity"`
	Version           string `json:"version"`
	Build             string `json:"build,omitempty"`
	TransactionID     string `json:"transactionId,omitempty"`
	Phase             string `json:"phase,omitempty"`
	LastSavedPhase    string `json:"lastSavedPhase,omitempty"`
	SnapshotKey       string `json:"snapshotKey,omitempty"`
	SnapshotFiles     int    `json:"snapshotFiles"`
	Checkpointed      bool   `json:"checkpointed"`
	OfferInvalidated  bool   `json:"offerInvalidated,omitempty"`
	Prepared          bool   `json:"prepared"`
	Started           bool   `json:"started"`
	CandidateVerified bool   `json:"candidateVerified"`
	PreviousVerified  bool   `json:"previousVerified"`
	Restored          bool   `json:"restored"`
	TerminalSaved     bool   `json:"terminalSaved"`
	Installed         bool   `json:"installed"`
	Downloaded        int64  `json:"downloaded"`
	Total             int64  `json:"total"`
}

// InstallFacts add what an installation is also bound to. Workspace returns a
// comparable identity and whether that workspace can be saved.
type InstallFacts interface {
	Facts
	Transaction() selfupdate.Transaction
	Workspace() (identity any, ready bool)
}

// InstallHost saves application state before the task starts, runs the work and
// takes over its settled outcome.
type InstallHost interface {
	InstallFacts
	Checkpoint() error
	Snapshot() (files []selfupdate.StateFile, key string, err error)
	Start(work func(context.Context) (publish func(Run[InstallFact, InstallFact]), err error))
	Settled(Settlement)
}

// Settlement is what the application must show once an installation ends.
type Settlement struct {
	transaction selfupdate.Transaction
	known       bool
	staged      bool
	installed   bool
	canceled    bool
	err         error
}

// Transaction returns the latest journal state when the installation saw one.
func (s Settlement) Transaction() (selfupdate.Transaction, bool) { return s.transaction, s.known }
func (s Settlement) Staged() bool                                { return s.staged }

// Completed reports an application that was installed or staged.
func (s Settlement) Completed() bool { return s.installed || s.staged }
func (s Settlement) Canceled() bool  { return s.canceled }
func (s Settlement) Err() error      { return s.err }

// Install is one admitted installation of one checked offer.
type Install struct {
	task            binding
	offer           *Offer
	workspace       any
	transaction     selfupdate.Transaction
	fromBuild       string
	cancelRequestID string
	cancelRequested bool
	progress        *progress
	fact            InstallFact
}

func (v *Install) Scope() selfupdate.Scope { return v.task.scope }
func (v *Install) Fact() InstallFact       { return v.fact }

// Owns reports whether generation is the task this installation started.
func (v *Install) Owns(generation uint64) bool { return v.task.owns(generation) }

// progress belongs to one worker. It never holds the lock during IO.
type progress struct {
	mu                sync.Mutex
	downloaded, total atomic.Int64
}

func (p *progress) report(done, total int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.total.Store(total)
	p.downloaded.Store(done)
}

func (p *progress) values() (int64, int64) { return p.downloaded.Load(), p.total.Load() }

type installOutcome struct {
	prepared      selfupdate.Transaction
	preparedSaved bool
	localInvalid  bool
	outcome       selfupdate.InstallOutcome
	observed      selfupdate.Transaction
	observedRead  bool
	loadErr, err  error
}

func (o installOutcome) safelyCanceled() bool {
	return errors.Is(o.err, context.Canceled) && o.loadErr == nil && (!o.outcome.Started || o.outcome.Phase == "failed" && o.outcome.TerminalSaved && (o.outcome.PreviousVerified || o.outcome.Restored))
}

// PrepareInstall binds the current offer. stateDir and build describe the
// running application.
func (c *Controller) PrepareInstall(h InstallFacts, stateDir, build string) (*Install, error) {
	task, err := bind(h)
	if err != nil {
		return nil, err
	}
	m := task.scope.Metadata()
	if m.StateDir != stateDir {
		return nil, fmt.Errorf("更新管理器不属于原应用状态目录")
	}
	offer, ok := c.installableOffer()
	if !ok {
		return nil, fmt.Errorf("缺少原检查结果的有效更新候选")
	}
	workspace, _ := h.Workspace()
	return &Install{
		task: task, offer: offer, workspace: workspace, transaction: h.Transaction(), fromBuild: build, progress: &progress{},
		fact: InstallFact{Target: m.Target, Identity: m.Identity, CurrentVersion: m.Version, Generation: m.Generation, Version: offer.summary.Version, Build: offer.summary.Build},
	}, nil
}

func (c *Controller) ValidInstall(h InstallFacts, v *Install) bool {
	if v == nil || h.Transaction() != v.transaction || !c.holdsOffer(v.offer) {
		return false
	}
	workspace, ready := h.Workspace()
	return ready && workspace == v.workspace && v.task.valid(h, c.install == v)
}

// ApplyInstall saves the application state through r, which commits before any
// task exists, then starts the installation.
func (c *Controller) ApplyInstall(h InstallHost, r Run[InstallFact, InstallFact], v *Install) error {
	if v == nil || v.task.started || !r.Live() || !c.ValidInstall(h, v) {
		return fmt.Errorf("缺少有效的正式安装合同")
	}
	if err := h.Checkpoint(); err != nil {
		r.Fail("update_snapshot_failed", err.Error())
		return err
	}
	next := v.fact
	next.Checkpointed = true
	if err := c.commit(r, v, "update.checkpoint.saved", next, nil); err != nil {
		return err
	}
	files, key, err := h.Snapshot()
	if err != nil {
		r.Fail("update_snapshot_failed", err.Error())
		return err
	}
	next.SnapshotFiles, next.SnapshotKey = len(files), key
	if err := c.commit(r, v, "update.snapshot.captured", next, nil); err != nil {
		return err
	}
	v.task.started = true
	c.install = v
	c.downloaded, c.total = 0, 0
	manager, scope, offer, report, fromBuild := v.task.manager, v.task.scope, v.offer, v.progress.report, v.fromBuild
	h.Start(func(ctx context.Context) (func(Run[InstallFact, InstallFact]), error) {
		o := runInstall(ctx, manager, scope, offer, report, fromBuild, files)
		taskErr := o.err
		// Cancellation is the terminal task result only after safe settlement.
		// A failure to restore or persist remains failed despite canceled download.
		if errors.Is(taskErr, context.Canceled) && !o.safelyCanceled() {
			taskErr = errors.New(taskErr.Error())
		}
		return func(r Run[InstallFact, InstallFact]) { c.publishInstall(h, r, v, o) }, taskErr
	})
	return nil
}

func runInstall(ctx context.Context, manager *selfupdate.Manager, scope selfupdate.Scope, offer *Offer, report func(int64, int64), fromBuild string, files []selfupdate.StateFile) installOutcome {
	var o installOutcome
	ctx, release, err := scope.Bind(ctx)
	if err != nil {
		o.err = err
		return o
	}
	defer release()
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	install := manager.Install
	if offer.summary.SwapOnExit {
		install = manager.StageOnExit
	}
	version, build := offer.summary.Version, offer.summary.Build
	entered := false
	o.err = offer.capability.Install(ctx, scope.Metadata().Target, report, func(apply func(context.Context) error) error {
		entered = true
		if err := ctx.Err(); err != nil {
			return err
		}
		var err error
		if build != "" {
			o.prepared, err = manager.PrepareLocal(ctx, version, fromBuild, build, files)
		} else {
			o.prepared, err = manager.Prepare(ctx, version, files)
		}
		if err != nil {
			return err
		}
		o.preparedSaved = true
		o.outcome, err = install(ctx, o.prepared, apply)
		return err
	})
	o.localInvalid = build != "" && !entered && o.err != nil && ctx.Err() == nil
	o.observed, o.loadErr = manager.Load()
	o.observedRead = true
	if o.preparedSaved && o.loadErr == nil && o.observed.ID != o.prepared.ID {
		o.loadErr = fmt.Errorf("原更新事务已变化")
	}
	o.err = errors.Join(o.err, o.loadErr)
	return o
}

func (c *Controller) commit(r Run[InstallFact, InstallFact], v *Install, kind string, next InstallFact, swap func()) error {
	return r.Commit(kind, v.fact, next, func() {
		v.fact = next
		r.Report(next)
		if swap != nil {
			swap()
		}
	})
}

// publishInstall reports each stage that actually happened, in order. A refused
// commit stops the rest.
func (c *Controller) publishInstall(h InstallHost, r Run[InstallFact, InstallFact], v *Install, o installOutcome) {
	if !r.Live() || !c.ValidInstall(h, v) {
		return
	}
	next := v.fact
	next.CancelRequestID = v.cancelRequestID
	next.Downloaded, next.Total = v.progress.values()
	if o.preparedSaved {
		next.Prepared, next.TransactionID, next.LastSavedPhase = true, o.prepared.ID, "preparing"
		if c.commit(r, v, "update.transaction.prepared", next, nil) != nil {
			return
		}
	}
	if o.outcome.Started {
		next.Started, next.LastSavedPhase = true, "installing"
		if v.offer.summary.SwapOnExit {
			next.LastSavedPhase = "staging"
		}
		if c.commit(r, v, "update.transaction.started", next, nil) != nil {
			return
		}
	}
	if o.outcome.CandidateVerified {
		next.CandidateVerified = true
		if c.commit(r, v, "update.application.verified", next, nil) != nil {
			return
		}
	}
	if o.outcome.PreviousVerified || o.outcome.Restored {
		next.PreviousVerified, next.Restored = o.outcome.PreviousVerified, o.outcome.Restored
		kind := "update.previous.verified"
		if o.outcome.Restored {
			kind = "update.application.restored"
		}
		if c.commit(r, v, kind, next, nil) != nil {
			return
		}
	}
	switch {
	case o.outcome.Phase != "":
		next.Phase, next.TerminalSaved, next.LastSavedPhase = o.outcome.Phase, o.outcome.TerminalSaved, o.outcome.LastSaved.Phase
		next.Installed = o.outcome.Phase == "installed" && o.outcome.TerminalSaved
		kind := "update.transaction.settled"
		if !o.outcome.TerminalSaved {
			kind = "update.transaction.unsaved"
		}
		if c.commit(r, v, kind, next, func() { c.settle(h, v, o) }) != nil {
			return
		}
	case o.localInvalid:
		next.OfferInvalidated = true
		if c.commit(r, v, "update.offer.invalidated", next, func() {
			c.rejectLocalOffer()
			c.settle(h, v, o)
		}) != nil {
			return
		}
	default:
		// No terminal domain write: runtime error/progress and result notification
		// carry the cancel reference without inventing a business effect.
		v.fact = next
		r.Report(next)
		c.settle(h, v, o)
	}
	if o.err != nil && !o.safelyCanceled() {
		r.Fail("update_install_failed", o.err.Error())
	}
}

func (c *Controller) settle(h InstallHost, v *Install, o installOutcome) {
	s := Settlement{installed: v.fact.Installed, staged: v.fact.Phase == "staged", canceled: o.safelyCanceled(), err: o.err}
	switch {
	case o.observedRead && o.loadErr == nil:
		s.transaction, s.known = o.observed, true
	case o.outcome.LastSaved.ID != "" && o.outcome.LastSaved.ID == o.prepared.ID:
		s.transaction, s.known = o.outcome.LastSaved, true
	case o.preparedSaved:
		s.transaction, s.known = o.prepared, true
	}
	c.downloaded, c.total = v.fact.Downloaded, v.fact.Total
	if s.Completed() {
		c.retireOffer(v.offer)
	}
	h.Settled(s)
}

// Progress returns the running installation's numbers, or those of the last one.
func (c *Controller) Progress() (downloaded, total int64) {
	if c.install != nil {
		return c.install.progress.values()
	}
	return c.downloaded, c.total
}

// CurrentInstall reports whether v is the installation that has been started.
func (c *Controller) CurrentInstall(v *Install) bool { return v != nil && c.install == v }

// LockProgress keeps v from finishing its download while a cancellation is
// admitted. The caller must call the returned function.
func (v *Install) LockProgress() func() {
	if v.progress == nil {
		return func() {}
	}
	v.progress.mu.Lock()
	return v.progress.mu.Unlock
}

// RequestInstallCancel marks v before the application cancels its task.
func (c *Controller) RequestInstallCancel(v *Install, requestID string) {
	v.cancelRequested, v.cancelRequestID = true, requestID
}

// ReleaseInstall drops everything a finished installation could still reach. It
// reports whether v was the current one of manager.
func (c *Controller) ReleaseInstall(v *Install, manager *selfupdate.Manager) bool {
	owned := c.install == v && v.task.manager == manager
	if c.install == v {
		c.install = nil
	}
	v.task.release()
	v.offer, v.workspace, v.progress = nil, nil, nil
	v.transaction = selfupdate.Transaction{}
	return owned
}
