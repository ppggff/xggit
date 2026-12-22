package app

import (
	"context"
	"fmt"
	"time"

	"xggit/internal/selfupdate"
	"xggit/internal/updatecontrol"
	"xggit/internal/updateexec"
)

// These capabilities stay with the application execution owner. UI projections
// receive only the copied offer summary and command/version references.
type updateBackend struct {
	checker  updateexec.Checker
	revealer updateexec.Revealer
}

func (b *updateBackend) UpdateChecker() updateexec.Checker { return b.checker }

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
	v, err := a.updates.checkControl.PrepareCheck(updateHost{a}, args.automaticUpdate)
	if err != nil {
		return nil, err
	}
	fact := a.updates.checkControl.Fact(v.Scope().Metadata())
	return &auxiliaryIntent{updateCheck: v, before: commandKernelTarget{Update: &fact}, after: commandKernelTarget{Update: &fact}}, nil
}

func (a *App) updateCheckValid(v *updatecontrol.Check) bool {
	return a.updates.checkControl.ValidCheck(updateHost{a}, v)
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
	return a.updates.checkControl.ApplyCheck(updateCheckHost{updateHost{a}, e, v}, v)
}

// updateHost gives the check controller read access to live application facts.
type updateHost struct{ a *App }

func (h updateHost) Closing() bool                { return h.a.closing }
func (h updateHost) ProjectionToken() string      { return h.a.updateProjectionToken() }
func (h updateHost) Manager() *selfupdate.Manager { return h.a.updates.manager }
func (h updateHost) Job() (uint64, bool)          { return h.a.updates.job.seq, h.a.updates.job.busy }
func (h updateHost) Backend() updatecontrol.Backend {
	// A nil *updateBackend must not become a non-nil interface.
	if h.a.updates.backend == nil {
		return nil
	}
	return h.a.updates.backend
}

// updateCheckHost runs one admitted check in the original update task slot.
type updateCheckHost struct {
	updateHost
	e     *uiCommandExecution
	check *updatecontrol.Check
}

func (h updateCheckHost) Start(work func(context.Context) (func(updatecontrol.Run), error)) {
	h.a.updates.installing = false
	h.e.result.Data = updatecontrol.Result{}
	h.a.fileTask(&h.a.updates.job, "check-update", func(ctx context.Context) (func(), error) {
		publish, err := work(ctx)
		if publish == nil {
			return nil, err
		}
		return func() { publish(updateCheckRun(h)) }, err
	})
}
func (h updateCheckHost) Recorded(version, build string, automatic bool) {
	h.a.recordUpdateCheck(time.Now(), version, build, !automatic || !h.a.prefs.AutoUpdateChecksDisabled)
}
func (h updateCheckHost) Failed(automatic bool) {
	if automatic {
		h.a.updates.job.err = ""
	}
	h.a.updates.checks.RecordFailure(time.Now())
}

// updateCheckRun binds a check's publication to its own command and task.
type updateCheckRun struct {
	updateHost
	e     *uiCommandExecution
	check *updatecontrol.Check
}

func (r updateCheckRun) Live() bool {
	task := r.a.commands.activeTask
	return r.e != nil && r.e.kernel.checkContext() && task != nil && task.execution == r.e && task.slot == &r.a.updates.job
}
func (r updateCheckRun) Commit(kind string, before, after updatecontrol.Fact, apply func()) error {
	task := r.a.commands.activeTask
	effect := commandKernelEffect{Kind: kind, Before: commandKernelTarget{Update: &before}, After: commandKernelTarget{Update: &after}}
	err := task.kernel.commit(r.a.updateCheckTaskGuard(r.check, task.slot, task.generation), []commandKernelEffect{effect}, func() UIStateToken {
		apply()
		return r.a.uiStateToken()
	})
	if err != nil {
		r.a.commandContentFailure(err)
	}
	return err
}
func (r updateCheckRun) Report(result updatecontrol.Result) { r.e.result.Data = result }
func (r updateCheckRun) Fail(code, message string)          { r.e.fail(code, message) }
