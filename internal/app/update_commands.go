package app

import (
	"context"
	"fmt"
	"time"

	"xggit/internal/selfupdate"
	"xggit/internal/updateexec"
)

// These capabilities stay with the application execution owner. UI projections
// receive only the copied offer summary and command/version references.
type updateBackend struct {
	checker  updateexec.Checker
	revealer updateexec.Revealer
}
type updateOffer struct {
	updateexec.Summary
	capability updateexec.Candidate
	version    uint64
}

type updateCheckIntent struct {
	manager         *selfupdate.Manager
	scope           selfupdate.Scope
	backend         *updateBackend
	beforeKey       string
	generation      uint64
	cancelRequested bool
	automatic       bool
	started         bool
	result          updateCheckResult
}
type commandKernelUpdate struct {
	LocalRejected  bool   `json:"localRejected,omitempty"`
	Target         string `json:"target"`
	Identity       string `json:"identity"`
	CurrentVersion string `json:"currentVersion"`
	Generation     uint64 `json:"generation"`
	OfferVersion   uint64 `json:"offerVersion"`
	Version        string `json:"version,omitempty"`
	Build          string `json:"build,omitempty"`
	Available      bool   `json:"available"`
	Checked        bool   `json:"checked"`
}
type updateCheckResult struct {
	LocalRejected bool   `json:"localRejected,omitempty"`
	Checked       bool   `json:"checked"`
	Available     bool   `json:"available"`
	Version       string `json:"version,omitempty"`
	Build         string `json:"build,omitempty"`
}

func updateReadCommand(id string) bool { return id == "updates.check" }
func (a *App) updateProjectionToken() string {
	u := &a.updates
	return "updates:" + a.commandRun() + ":" + preferenceKey(struct {
		Manager, Backend                           string
		Offer, Job, Reveal                         uint64
		Busy, RevealBusy, Checked, CancelRequested bool
		Transaction                                selfupdate.Transaction
	}{fmt.Sprintf("%p", u.manager), fmt.Sprintf("%p", u.backend), u.offerVersion, u.job.seq, u.revealJob.seq, u.job.busy, u.revealJob.busy, u.checked, a.updateCancellationPending(), u.transaction})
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
	u := &a.updates
	scope, err := u.manager.Capture()
	if err != nil {
		return nil, err
	}
	if u.backend == nil || u.backend.checker == nil || u.backend.checker.Target() != scope.Metadata().Target {
		return nil, fmt.Errorf("缺少原应用的更新执行器")
	}
	v := &updateCheckIntent{manager: u.manager, scope: scope, backend: u.backend, beforeKey: a.updateProjectionToken(), generation: u.job.seq + 1, automatic: args.automaticUpdate}
	fact := a.updateExecutionFact(scope.Metadata())
	return &auxiliaryIntent{updateCheck: v, before: commandKernelTarget{Update: &fact}, after: commandKernelTarget{Update: &fact}}, nil
}

func (a *App) updateExecutionFact(metadata selfupdate.Metadata) commandKernelUpdate {
	u := &a.updates
	fact := commandKernelUpdate{LocalRejected: u.localRejected, Target: metadata.Target, Identity: metadata.Identity, CurrentVersion: metadata.Version, Generation: metadata.Generation, OfferVersion: u.offerVersion, Checked: u.checked, Available: u.candidate != nil}
	if u.candidate != nil {
		fact.Version = u.candidate.Version
		fact.Build = u.candidate.Build
	}
	return fact
}
func (a *App) updateCheckValid(v *updateCheckIntent) bool {
	if v == nil || a.closing || v.manager == nil || a.updates.manager != v.manager || a.updates.backend != v.backend || !v.scope.Current() {
		return false
	}
	if !v.started {
		return !a.updates.job.busy && a.updateProjectionToken() == v.beforeKey && a.updates.job.seq+1 == v.generation
	}
	return a.updates.currentCheck == v && a.updates.job.seq == v.generation
}
func (a *App) updateCheckTaskGuard(v *updateCheckIntent, j *job, generation uint64) commandKernelGuard {
	if !a.updateCheckValid(v) || !v.started || j != &a.updates.job || generation != v.generation {
		return invalidLifecycleGuard()
	}
	return commandKernelGuard{Requests: []commandKernelRequestFence{{Lane: "update-check:" + v.scope.Metadata().Target, Generation: generation}}}
}

func (a *App) applyUpdateCheck(e *uiCommandExecution, v *updateCheckIntent) error {
	if e == nil || e.kernel == nil || !e.kernel.checkContext() || e.result.CommandID != "updates.check" || v == nil || v.started || !a.updateCheckValid(v) {
		return fmt.Errorf("缺少有效的正式更新检查合同")
	}
	u := &a.updates
	v.started = true
	u.currentCheck = v
	u.installing = false
	e.result.Data = v.result
	scope, checker := v.scope, v.backend.checker
	a.fileTask(&u.job, "check-update", func(ctx context.Context) (func(), error) {
		ctx, release, err := scope.Bind(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		candidate, checkInfo, err := checker.Check(ctx)
		var offered *updateOffer
		if err == nil && candidate != nil {
			info := candidate.Summary()
			if !selfupdate.ValidVersion(info.Version) {
				err = fmt.Errorf("更新版本格式无效")
			} else {
				offered = &updateOffer{Summary: info, capability: candidate}
			}
		}
		if ctx.Err() != nil {
			err = ctx.Err()
			offered = nil
		}
		return func() { a.publishUpdateCheck(e, v, offered, checkInfo, err) }, err
	})
	return nil
}

func (a *App) publishUpdateCheck(e *uiCommandExecution, v *updateCheckIntent, offered *updateOffer, info updateexec.CheckInfo, readErr error) {
	task := a.commands.activeTask
	if e == nil || !e.kernel.checkContext() || !a.updateCheckValid(v) || task == nil || task.execution != e || task.slot != &a.updates.job {
		return
	}
	before := a.updateExecutionFact(v.scope.Metadata())
	if readErr != nil {
		if before.Build != "" {
			// An offline fallback must not keep a missing or rejected local offer live.
			after := before
			after.Available, after.Version, after.Build = false, "", ""
			after.OfferVersion++
			after.LocalRejected = info.LocalRejected
			effect := commandKernelEffect{Kind: "update.offer.invalidated", Before: commandKernelTarget{Update: &before}, After: commandKernelTarget{Update: &after}}
			if err := task.kernel.commit(a.updateCheckTaskGuard(v, task.slot, task.generation), []commandKernelEffect{effect}, func() UIStateToken {
				a.updates.localRejected = info.LocalRejected
				a.updates.candidate = nil
				a.updates.offerVersion = after.OfferVersion
				return a.uiStateToken()
			}); err != nil {
				a.commandContentFailure(err)
				return
			}
		} else {
			a.updates.localRejected = info.LocalRejected
		}
		if v.automatic {
			a.updates.job.err = ""
		}
		a.updates.checks.RecordFailure(time.Now())
		e.fail("update_check_failed", readErr.Error())
		return
	}
	after := before
	after.LocalRejected = info.LocalRejected
	after.Checked = true
	after.Available = offered != nil
	after.Version, after.Build = "", ""
	after.OfferVersion++
	if offered != nil {
		after.Version, after.Build = offered.Version, offered.Build
		offered.version = after.OfferVersion
	}
	if err := task.kernel.commit(a.updateCheckTaskGuard(v, task.slot, task.generation), []commandKernelEffect{{Kind: "update.checked", Before: commandKernelTarget{Update: &before}, After: commandKernelTarget{Update: &after}}}, func() UIStateToken {
		a.updates.localRejected = after.LocalRejected
		a.updates.checked = true
		a.updates.candidate = offered
		a.updates.offerVersion = after.OfferVersion
		a.recordUpdateCheck(time.Now(), after.Version, after.Build, !v.automatic || !a.prefs.AutoUpdateChecksDisabled)
		v.result = updateCheckResult{LocalRejected: after.LocalRejected, Checked: true, Available: offered != nil, Version: after.Version, Build: after.Build}
		e.result.Data = v.result
		return a.uiStateToken()
	}); err != nil {
		a.commandContentFailure(err)
	}
}
