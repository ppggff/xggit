package app

import (
	"context"
	"fmt"
	"time"

	"xggit/internal/selfupdate"
	"xggit/internal/sessionstate"
	"xggit/internal/updatecontrol"
	"xggit/internal/updateexec"
)

// These capabilities stay with the application execution owner. UI projections
// receive only the copied offer summary and command/version references.
type updateBackend struct {
	checker  updateexec.Checker
	revealer updateexec.Revealer
}

func (b *updateBackend) UpdateChecker() updateexec.Checker     { return b.checker }
func (b *updateBackend) RecoveryRevealer() updateexec.Revealer { return b.revealer }

func updateReadCommand(id string) bool { return id == "updates.check" }
func (a *App) updateProjectionToken() string {
	u := &a.updates
	return "updates:" + a.commandRun() + ":" + preferenceKey(struct {
		Manager, Backend                           string
		Offer, Job, Reveal                         uint64
		Busy, RevealBusy, Checked, CancelRequested bool
		Transaction                                selfupdate.Transaction
	}{fmt.Sprintf("%p", u.manager), fmt.Sprintf("%p", u.backend), u.checkControl.OfferVersion(), u.job.seq, u.revealJob.seq, u.job.busy, u.revealJob.busy, u.checkControl.Checked(), a.updateCancellationPending(), u.transaction})
}

func (a *App) resolveUpdateCheck(args uiCommandArgs) (*auxiliaryIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if reason := a.updateCommandDisabled("updates.check"); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.updateProjectionToken() {
		return nil, fmt.Errorf("更新状态已变化，请重新查询")
	}
	v, err := a.updates.checkControl.PrepareCheck(updateHost{a, &a.updates.job}, args.automaticUpdate)
	if err != nil {
		return nil, err
	}
	fact := a.updates.checkControl.Fact(v.Scope().Metadata())
	return &auxiliaryIntent{updateCheck: v, before: commandKernelTarget{Update: &fact}, after: commandKernelTarget{Update: &fact}}, nil
}

func (a *App) updateCheckValid(v *updatecontrol.Check) bool {
	return a.updates.checkControl.ValidCheck(updateHost{a, &a.updates.job}, v)
}
func (a *App) updateCheckTaskGuard(v *updatecontrol.Check, j *job, generation uint64) commandKernelGuard {
	if !a.updateCheckValid(v) || j != &a.updates.job || !v.Owns(generation) {
		return invalidLifecycleGuard()
	}
	return commandKernelGuard{Requests: []commandKernelRequestFence{{Lane: "update-check:" + v.Scope().Metadata().Target, Generation: generation}}}
}

func (a *App) applyUpdateCheck(e *uiCommandExecution, v *updatecontrol.Check) error {
	if e == nil || e.kernel == nil || !e.kernel.checkContext() || e.result.CommandID != "updates.check" {
		return fmt.Errorf("缺少有效的正式更新检查合同")
	}
	return a.updates.checkControl.ApplyCheck(updateCheckHost{updateHost{a, &a.updates.job}, e, v}, v)
}

// updateHost gives a controller read access to live application facts and to
// the task slot it was made for.
type updateHost struct {
	a    *App
	slot *job
}

func (h updateHost) Closing() bool                       { return h.a.closing }
func (h updateHost) ProjectionToken() string             { return h.a.updateProjectionToken() }
func (h updateHost) Manager() *selfupdate.Manager        { return h.a.updates.manager }
func (h updateHost) Transaction() selfupdate.Transaction { return h.a.updates.transaction }
func (h updateHost) Job() (uint64, bool)                 { return h.slot.seq, h.slot.busy }
func (h updateHost) Backend() updatecontrol.Backend {
	// A nil *updateBackend must not become a non-nil interface.
	if h.a.updates.backend == nil {
		return nil
	}
	return h.a.updates.backend
}

// updateWorkspace is the identity of the workspace an installation snapshots.
type updateWorkspace struct {
	runtime *workspaceRuntime
	store   *sessionstate.Store
}

func (h updateHost) Workspace() (any, bool) {
	w := h.a.resume
	if w == nil || w.blocked || w.store == nil {
		return nil, false
	}
	return updateWorkspace{w, w.store}, true
}

// updateRun binds a publication to its own command, task slot and guard. F is
// the receipt value and R the command's data.
type updateRun[F, R any] struct {
	updateHost
	e      *uiCommandExecution
	guard  func(*job, uint64) commandKernelGuard
	target func(*F) commandKernelTarget
}

func (r updateRun[F, R]) Live() bool {
	task := r.a.commands.activeTask
	return r.e != nil && r.e.kernel.checkContext() && task != nil && task.execution == r.e && task.slot == r.slot
}
func (r updateRun[F, R]) Commit(kind string, before, after F, apply func()) error {
	task := r.a.commands.activeTask
	effect := commandKernelEffect{Kind: kind, Before: r.target(&before), After: r.target(&after)}
	err := task.kernel.commit(r.guard(task.slot, task.generation), []commandKernelEffect{effect}, func() UIStateToken {
		apply()
		return r.a.uiStateToken()
	})
	if err != nil {
		r.a.commandContentFailure(err)
	}
	return err
}
func (r updateRun[F, R]) Report(result R)           { r.e.result.Data = result }
func (r updateRun[F, R]) Fail(code, message string) { r.e.fail(code, message) }

// updateCheckHost runs one admitted check in the original update task slot.
type updateCheckHost struct {
	updateHost
	e     *uiCommandExecution
	check *updatecontrol.Check
}

func (h updateCheckHost) Start(work func(context.Context) (func(updatecontrol.Run[updatecontrol.Fact, updatecontrol.Result]), error)) {
	h.a.updates.installing = false
	h.e.result.Data = updatecontrol.Result{}
	run := updateRun[updatecontrol.Fact, updatecontrol.Result]{
		updateHost: h.updateHost, e: h.e,
		guard: func(j *job, generation uint64) commandKernelGuard {
			return h.a.updateCheckTaskGuard(h.check, j, generation)
		},
		target: func(fact *updatecontrol.Fact) commandKernelTarget { return commandKernelTarget{Update: fact} },
	}
	h.a.fileTask(h.slot, "check-update", func(ctx context.Context) (func(), error) {
		publish, err := work(ctx)
		if publish == nil {
			return nil, err
		}
		return func() { publish(run) }, err
	})
}
func (h updateCheckHost) Recorded(version, build string, automatic bool) {
	h.a.recordUpdateCheck(time.Now(), version, build, !automatic || !h.a.prefs.AutoUpdateChecksDisabled)
}
func (h updateCheckHost) Failed(automatic bool) {
	if automatic {
		h.slot.err = ""
	}
	h.a.updates.checks.RecordFailure(time.Now())
}
