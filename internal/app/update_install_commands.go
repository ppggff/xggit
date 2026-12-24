package app

import (
	"context"
	"fmt"
	"path/filepath"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdkernel"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecontrol"
)

var installationFact = cmdkernel.NewFact[updatecontrol.InstallFact](60, "installation")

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
	v, err := a.updates.checkControl.PrepareInstall(updateHost{a, &a.updates.job}, filepath.Clean(filepath.Dir(prefPath())), buildinfo.Build)
	if err != nil {
		return nil, err
	}
	fact := v.Fact()
	return &auxiliaryIntent{updateInstall: v, before: cmdkernel.Target{Facts: cmdkernel.Facts{installationFact.Of(&fact)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{installationFact.Of(&fact)}}}, nil
}
func (a *App) updateInstallValid(v *updatecontrol.Install) bool {
	return a.updates.checkControl.ValidInstall(updateHost{a, &a.updates.job}, v)
}
func (a *App) updateInstallTaskGuard(v *updatecontrol.Install, j *job, generation uint64) cmdkernel.Guard {
	if !a.updateInstallValid(v) || j != &a.updates.job || !v.Owns(generation) {
		return invalidLifecycleGuard()
	}
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "update-install:" + v.Scope().Metadata().Target, Generation: generation}}}
}
func (a *App) applyUpdateInstall(e *uiCommandExecution, v *updatecontrol.Install) error {
	if e == nil || e.kernel == nil || e.result.CommandID != "updates.install" {
		return fmt.Errorf("缺少有效的正式安装合同")
	}
	h := updateInstallHost{updateHost{a, &a.updates.job}, e, v}
	return a.updates.checkControl.ApplyInstall(h, updateInstallAdmission{h}, v)
}

// updateInstallAdmission publishes the snapshot steps of an admitted command
// before its task exists.
type updateInstallAdmission struct{ updateInstallHost }

func (r updateInstallAdmission) Live() bool { return r.e.kernel.CheckContext() }
func (r updateInstallAdmission) Commit(kind string, before, after updatecontrol.InstallFact, apply func()) error {
	if r.a.commands.activeTask != nil {
		return fmt.Errorf("缺少原安装任务发布合同")
	}
	if !r.a.updateInstallValid(r.install) {
		return fmt.Errorf("原安装目标已变化")
	}
	effect := cmdkernel.Effect{Kind: kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{installationFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{installationFact.Of(&after)}}}
	return r.e.kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{effect}, func() cmdkernel.StateToken {
		apply()
		return r.a.uiStateToken()
	})
}
func (r updateInstallAdmission) Report(result updatecontrol.InstallFact) { r.e.result.Data = result }
func (r updateInstallAdmission) Fail(code, message string) {
	r.slot.err = message
	r.e.fail(code, message)
}

// updateInstallHost runs one admitted installation in the update task slot. An
// installed application cannot be undone by a late cancellation, so the
// returned outcome settles the task.
type updateInstallHost struct {
	updateHost
	e       *uiCommandExecution
	install *updatecontrol.Install
}

func (h updateInstallHost) Checkpoint() error { return h.a.checkpoint(true) }
func (h updateInstallHost) Snapshot() ([]selfupdate.StateFile, string, error) {
	files, err := h.a.captureUpdateStateFiles()
	if err != nil {
		return nil, "", err
	}
	return files, cmdkernel.Key(files), nil
}
func (h updateInstallHost) Start(work func(context.Context) (func(updatecontrol.Run[updatecontrol.InstallFact, updatecontrol.InstallFact]), error)) {
	a, e := h.a, h.e
	a.updates.installing = true
	run := updateRun[updatecontrol.InstallFact, updatecontrol.InstallFact]{
		updateHost: h.updateHost, e: e,
		guard: func(j *job, generation uint64) cmdkernel.Guard {
			return a.updateInstallTaskGuard(h.install, j, generation)
		},
		target: func(fact *updatecontrol.InstallFact) cmdkernel.Target {
			return cmdkernel.Target{Facts: cmdkernel.Facts{installationFact.Of(fact)}}
		},
	}
	a.runTask(e, a.commands.activeTask, h.slot, "", "install-update", taskResources{}, cmdkernel.SettleCanceledTransaction, func(ctx context.Context) (func(), error) {
		publish, err := work(ctx)
		return func() { publish(run) }, err
	})
}
func (h updateInstallHost) Settled(s updatecontrol.Settlement) {
	u, j := &h.a.updates, h.slot
	if transaction, ok := s.Transaction(); ok {
		u.transaction = transaction
	}
	u.installing = false
	if s.Staged() {
		u.stagedHere = h.install.Fact().TransactionID
	}
	switch {
	case s.Canceled():
		j.completed, j.err, j.result = false, h.a.tr("下载已取消"), "canceled"
	case s.Err() != nil:
		j.completed, j.err, j.result = false, s.Err().Error(), "error"
	case s.Completed():
		j.completed, j.err, j.result = true, "", "ok"
	}
}
