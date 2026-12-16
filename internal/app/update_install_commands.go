package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"xggit/internal/buildinfo"
	"xggit/internal/selfupdate"
	"xggit/internal/sessionstate"
)

// Each worker gets its own progress object. It never borrows updateState;
// terminal publication copies final numbers before releasing this object.
type updateDownloadProgress struct {
	mu                sync.Mutex
	downloaded, total atomic.Int64
}
type updateInstallIntent struct {
	manager         *selfupdate.Manager
	scope           selfupdate.Scope
	offer           *updateOffer
	workspace       *workspaceRuntime
	store           *sessionstate.Store
	transaction     selfupdate.Transaction
	beforeKey       string
	generation      uint64
	cancelRequested bool
	cancelRequestID string
	started         bool
	progress        *updateDownloadProgress
	result          commandKernelInstallation
}
type commandKernelInstallation struct {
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
type updateInstallCompletion struct {
	prepared      selfupdate.Transaction
	preparedSaved bool
	localInvalid  bool
	outcome       selfupdate.InstallOutcome
	observed      selfupdate.Transaction
	observedRead  bool
	loadErr, err  error
}

func (a *App) updateProgressValues() (int64, int64) {
	if p := a.updates.installationProgress; p != nil {
		return p.downloaded.Load(), p.total.Load()
	}
	return a.updates.downloaded.Load(), a.updates.total.Load()
}
func (a *App) resolveUpdateInstall(args uiCommandArgs) (*auxiliaryIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if reason := a.updateCommandDisabled("updates.install"); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.updateProjectionToken() {
		return nil, fmt.Errorf("更新状态已变化，请重新查询")
	}
	u := &a.updates
	scope, err := u.manager.Capture()
	if err != nil {
		return nil, err
	}
	if scope.Metadata().StateDir != filepath.Clean(filepath.Dir(prefPath())) {
		return nil, fmt.Errorf("更新管理器不属于原应用状态目录")
	}
	if u.candidate == nil || u.candidate.capability == nil || !selfupdate.ValidVersion(u.candidate.Version) || u.candidate.version != u.offerVersion {
		return nil, fmt.Errorf("缺少原检查结果的有效更新候选")
	}
	v := &updateInstallIntent{manager: u.manager, scope: scope, offer: u.candidate, workspace: a.resume, store: a.resume.store, transaction: u.transaction, beforeKey: a.updateProjectionToken(), generation: u.job.seq + 1, progress: &updateDownloadProgress{}}
	v.result = commandKernelInstallation{Target: scope.Metadata().Target, Identity: scope.Metadata().Identity, CurrentVersion: scope.Metadata().Version, Generation: scope.Metadata().Generation, Version: v.offer.Version, Build: v.offer.Build}
	return &auxiliaryIntent{updateInstall: v, before: commandKernelTarget{Installation: &v.result}, after: commandKernelTarget{Installation: &v.result}}, nil
}
func (a *App) updateInstallValid(v *updateInstallIntent) bool {
	if v == nil || a.closing || v.manager == nil || a.updates.manager != v.manager || a.updates.transaction != v.transaction || !v.scope.Current() || a.resume != v.workspace || v.workspace == nil || v.workspace.blocked || v.workspace.store == nil || v.workspace.store != v.store || a.updates.candidate != v.offer || v.offer == nil || v.offer.version != a.updates.offerVersion {
		return false
	}
	if !v.started {
		return !a.updates.job.busy && a.updates.job.seq+1 == v.generation && a.updateProjectionToken() == v.beforeKey
	}
	return a.updates.currentInstall == v && a.updates.job.seq == v.generation && a.updates.installationProgress == v.progress
}
func (a *App) updateInstallTaskGuard(v *updateInstallIntent, j *job, generation uint64) commandKernelGuard {
	if !a.updateInstallValid(v) || !v.started || j != &a.updates.job || generation != v.generation {
		return invalidLifecycleGuard()
	}
	return commandKernelGuard{Requests: []commandKernelRequestFence{{Lane: "update-install:" + v.scope.Metadata().Target, Generation: generation}}}
}

func (a *App) publishUpdateInstallation(e *uiCommandExecution, v *updateInstallIntent, kind string, next commandKernelInstallation, swap func()) error {
	before := v.result
	publish := func() UIStateToken {
		v.result = next
		e.result.Data = next
		if swap != nil {
			swap()
		}
		return a.uiStateToken()
	}
	effects := []commandKernelEffect{{Kind: kind, Before: commandKernelTarget{Installation: &before}, After: commandKernelTarget{Installation: &next}}}
	if task := a.commands.activeTask; task != nil {
		if task.execution != e || task.slot != &a.updates.job {
			return fmt.Errorf("缺少原安装任务发布合同")
		}
		return task.kernel.commit(a.updateInstallTaskGuard(v, task.slot, task.generation), effects, publish)
	}
	if v.started || !a.updateInstallValid(v) {
		return fmt.Errorf("原安装目标已变化")
	}
	return e.kernel.commitGuard(commandKernelGuard{}, commandKernelGuard{}, effects, publish)
}

func (a *App) applyUpdateInstall(e *uiCommandExecution, v *updateInstallIntent) error {
	if e == nil || e.kernel == nil || !e.kernel.checkContext() || e.result.CommandID != "updates.install" || v == nil || v.started || !a.updateInstallValid(v) {
		return fmt.Errorf("缺少有效的正式安装合同")
	}
	if err := a.checkpoint(true); err != nil {
		a.updates.job.err = err.Error()
		e.fail("update_snapshot_failed", err.Error())
		return err
	}
	checkpoint := v.result
	checkpoint.Checkpointed = true
	if err := a.publishUpdateInstallation(e, v, "update.checkpoint.saved", checkpoint, nil); err != nil {
		return err
	}
	files, err := a.captureUpdateStateFiles()
	if err != nil {
		a.updates.job.err = err.Error()
		e.fail("update_snapshot_failed", err.Error())
		return err
	}
	snapshot := v.result
	snapshot.SnapshotFiles = len(files)
	snapshot.SnapshotKey = preferenceKey(files)
	if err := a.publishUpdateInstallation(e, v, "update.snapshot.captured", snapshot, nil); err != nil {
		return err
	}
	u := &a.updates
	v.started = true
	u.currentInstall = v
	u.installationProgress = v.progress
	u.installing = true
	u.downloaded.Store(0)
	u.total.Store(0)
	scope, manager, candidate, target, version, progress := v.scope, v.manager, v.offer.capability, v.scope.Metadata().Target, v.offer.Version, v.progress
	fromBuild, build := buildinfo.Build, v.offer.Build
	install := manager.Install
	if v.offer.SwapOnExit {
		install = manager.StageOnExit
	}
	a.runTask(e, a.commands.activeTask, &u.job, "", "install-update", taskResources{}, settleCanceledTransaction, func(ctx context.Context) (func(), error) {
		completion := updateInstallCompletion{}
		bound, release, bindErr := scope.Bind(ctx)
		if bindErr != nil {
			completion.err = bindErr
			return func() { a.finishUpdateInstall(e, v, completion) }, bindErr
		}
		defer release()
		workCtx, cancel := context.WithTimeout(bound, 5*time.Minute)
		defer cancel()
		entered := false
		completion.err = candidate.Install(workCtx, target, progress.report, func(apply func(context.Context) error) error {
			entered = true
			if err := workCtx.Err(); err != nil {
				return err
			}
			var err error
			if build != "" {
				completion.prepared, err = manager.PrepareLocal(workCtx, version, fromBuild, build, files)
			} else {
				completion.prepared, err = manager.Prepare(workCtx, version, files)
			}
			if err != nil {
				return err
			}
			completion.preparedSaved = true
			completion.outcome, err = install(workCtx, completion.prepared, apply)
			return err
		})
		completion.localInvalid = build != "" && !entered && completion.err != nil && workCtx.Err() == nil
		completion.observed, completion.loadErr = manager.Load()
		completion.observedRead = true
		if completion.preparedSaved && completion.loadErr == nil && completion.observed.ID != completion.prepared.ID {
			completion.loadErr = fmt.Errorf("原更新事务已变化")
		}
		completion.err = errors.Join(completion.err, completion.loadErr)
		taskErr := completion.err
		// Cancellation is the terminal task result only after safe settlement.
		// A failure to restore or persist remains failed despite canceled download.
		if errors.Is(taskErr, context.Canceled) && !completion.safelyCanceled() {
			taskErr = errors.New(taskErr.Error())
		}
		return func() { a.finishUpdateInstall(e, v, completion) }, taskErr
	})
	return nil
}
func (c updateInstallCompletion) safelyCanceled() bool {
	return errors.Is(c.err, context.Canceled) && c.loadErr == nil && (!c.outcome.Started || c.outcome.Phase == "failed" && c.outcome.TerminalSaved && (c.outcome.PreviousVerified || c.outcome.Restored))
}
func (a *App) finishUpdateInstall(e *uiCommandExecution, v *updateInstallIntent, c updateInstallCompletion) {
	if e == nil || !e.kernel.checkContext() || !a.updateInstallValid(v) || a.commands.activeTask == nil {
		return
	}
	next := v.result
	next.CancelRequestID = v.cancelRequestID
	next.Downloaded, next.Total = v.progress.downloaded.Load(), v.progress.total.Load()
	if c.preparedSaved {
		next.Prepared = true
		next.TransactionID = c.prepared.ID
		next.LastSavedPhase = "preparing"
		if err := a.publishUpdateInstallation(e, v, "update.transaction.prepared", next, nil); err != nil {
			a.commandContentFailure(err)
			return
		}
	}
	o := c.outcome
	if o.Started {
		next.Started = true
		next.LastSavedPhase = "installing"
		if v.offer.SwapOnExit {
			next.LastSavedPhase = "staging"
		}
		if err := a.publishUpdateInstallation(e, v, "update.transaction.started", next, nil); err != nil {
			a.commandContentFailure(err)
			return
		}
	}
	if o.CandidateVerified {
		next.CandidateVerified = true
		if err := a.publishUpdateInstallation(e, v, "update.application.verified", next, nil); err != nil {
			a.commandContentFailure(err)
			return
		}
	}
	if o.PreviousVerified || o.Restored {
		next.PreviousVerified, next.Restored = o.PreviousVerified, o.Restored
		kind := "update.previous.verified"
		if o.Restored {
			kind = "update.application.restored"
		}
		if err := a.publishUpdateInstallation(e, v, kind, next, nil); err != nil {
			a.commandContentFailure(err)
			return
		}
	}
	if o.Phase != "" {
		next.Phase, next.TerminalSaved = o.Phase, o.TerminalSaved
		next.LastSavedPhase = o.LastSaved.Phase
		next.Installed = o.Phase == "installed" && o.TerminalSaved
		kind := "update.transaction.settled"
		if !o.TerminalSaved {
			kind = "update.transaction.unsaved"
		}
		if err := a.publishUpdateInstallation(e, v, kind, next, func() { a.installUpdateSettlement(v, c, next) }); err != nil {
			a.commandContentFailure(err)
			return
		}
	} else if c.localInvalid {
		next.OfferInvalidated = true
		if err := a.publishUpdateInstallation(e, v, "update.offer.invalidated", next, func() {
			a.updates.localRejected = true
			a.updates.candidate = nil
			a.updates.offerVersion++
			a.installUpdateSettlement(v, c, next)
		}); err != nil {
			a.commandContentFailure(err)
			return
		}
	} else {
		// No terminal domain write: runtime error/progress and result notification
		// carry the cancel reference without inventing a business effect.
		v.result = next
		e.result.Data = next
		a.installUpdateSettlement(v, c, next)
	}
	if c.err != nil && !c.safelyCanceled() {
		e.fail("update_install_failed", c.err.Error())
	}
}
func (a *App) installUpdateSettlement(v *updateInstallIntent, c updateInstallCompletion, next commandKernelInstallation) {
	if c.observedRead && c.loadErr == nil {
		a.updates.transaction = c.observed
	} else if c.outcome.LastSaved.ID != "" && c.outcome.LastSaved.ID == c.prepared.ID {
		a.updates.transaction = c.outcome.LastSaved
	} else if c.preparedSaved {
		a.updates.transaction = c.prepared
	}
	a.updates.downloaded.Store(next.Downloaded)
	a.updates.total.Store(next.Total)
	a.updates.installing = false
	if next.Phase == "staged" {
		a.updates.stagedHere = next.TransactionID
	}
	if (next.Installed || next.Phase == "staged") && a.updates.candidate == v.offer {
		a.updates.candidate = nil
		a.updates.offerVersion++
	}
	if c.err != nil {
		a.updates.job.completed = false
		if c.safelyCanceled() {
			a.updates.job.err = a.tr("下载已取消")
			a.updates.job.result = "canceled"
		} else {
			a.updates.job.err = c.err.Error()
			a.updates.job.result = "error"
		}
		return
	}
	if next.Installed || next.Phase == "staged" {
		a.updates.job.err = ""
		a.updates.job.result = "ok"
		a.updates.job.completed = true
	}
}

func (p *updateDownloadProgress) report(done, total int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.total.Store(total)
	p.downloaded.Store(done)
}
