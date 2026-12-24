package app

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecontrol"
)

type updateCancelTarget struct {
	manager   *selfupdate.Manager
	scope     selfupdate.Scope
	execution *cmdexec.Execution
	check     *updatecontrol.Check
	install   *updatecontrol.Install
	fact      updatecontrol.Fact
}

func (a *App) updateCancellationPending() bool {
	return a.updates.checkControl.CancelRequested()
}
func (a *App) updateCancelToken() string {
	u := &a.updates
	if !u.job.Busy || u.job.Command == nil || u.job.Command.Execution == nil {
		return ""
	}
	root := u.job.Command.Execution
	done, total := u.checkControl.Progress()
	return "update-task:" + a.commandRun() + ":" + cmdkernel.Key(struct {
		Execution, Projection             string
		Generation                        uint64
		Installing, Completing, Requested bool
	}{root.Result.RequestID, a.updateProjectionToken(), u.job.Seq, u.installing, u.installing && total > 0 && done >= total, a.updateCancellationPending()})
}
func (a *App) resolveUpdateCancel(args cmdexec.Args) (*taskCancelIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if reason := a.updateCommandDisabled("updates.cancel"); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.updateProjectionToken() {
		return nil, fmt.Errorf("更新状态已变化，请重新查询")
	}
	if args.TaskToken != "" && args.TaskToken != a.updateCancelToken() {
		return nil, fmt.Errorf("更新任务已变化，请重新查询")
	}
	return a.prepareUpdateCancelTarget()
}
func (a *App) prepareUpdateCancelTarget() (*taskCancelIntent, error) {
	u := &a.updates
	if u.job.Command == nil || u.job.Command.Execution == nil || u.job.Command.Kernel == nil || u.job.Command.Execution.Kernel == nil || u.job.Command.Done || u.job.Command.Kernel.Done {
		return nil, fmt.Errorf("缺少原更新执行及任务合同")
	}
	original := u.job.Command.Execution
	p := &updateCancelTarget{manager: u.manager, execution: original}
	name := "update-check"
	switch original.Result.CommandID {
	case "updates.check":
		if auxiliaryOf(original) == nil || !u.checkControl.CurrentCheck(auxiliaryOf(original).updateCheck) {
			return nil, fmt.Errorf("缺少原正式检查合同")
		}
		p.check = auxiliaryOf(original).updateCheck
		p.scope = p.check.Scope()
	case "updates.install":
		if auxiliaryOf(original) == nil || !u.checkControl.CurrentInstall(auxiliaryOf(original).updateInstall) {
			return nil, fmt.Errorf("缺少原正式安装合同")
		}
		p.install = auxiliaryOf(original).updateInstall
		p.scope = p.install.Scope()
		name = "update-install"
	default:
		return nil, fmt.Errorf("不是可取消的正式更新任务")
	}
	p.fact = u.checkControl.Fact(p.scope.Metadata())
	v := &taskCancelIntent{updateCancel: p, ref: commandJobRef{job: &u.job, name: name}, generation: u.job.Seq}
	v.guard = cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "update-cancel:" + original.Result.RequestID, Generation: v.generation}, {Lane: "update-manager:" + p.fact.Target, Generation: p.scope.Metadata().Generation}}}
	if !a.updateCancelValid(v) {
		return nil, fmt.Errorf("原更新任务已变化，请重新查询")
	}
	return v, nil
}
func (a *App) updateCancelValid(v *taskCancelIntent) bool {
	if v == nil || v.updateCancel == nil || a.closing || v.ref.job != &a.updates.job || v.ref.owner != nil || v.ref.page != nil || len(v.related) != 0 || v.logScope != "" {
		return false
	}
	u, p := &a.updates, v.updateCancel
	command := u.job.Command
	if p.manager == nil || u.manager != p.manager || !p.scope.Current() || !u.job.Busy || u.job.Cancel == nil || u.job.Seq != v.generation || command == nil || command.Kernel == nil || command.Done || command.Kernel.Done || command.Execution != p.execution || p.execution == nil || p.execution.Kernel == nil || !p.execution.Kernel.Running() || p.execution.Kernel.Ctx.Err() != nil || a.updateCancellationPending() {
		return false
	}
	if p.check != nil && p.install == nil {
		return v.ref.name == "update-check" && !u.installing && u.checkControl.CurrentCheck(p.check) && a.updateCheckValid(p.check)
	}
	if p.install != nil && p.check == nil {
		done, total := u.checkControl.Progress()
		return v.ref.name == "update-install" && u.installing && a.updateInstallValid(p.install) && !(total > 0 && done >= total)
	}
	return false
}
func (a *App) updateCancelGuard(v *taskCancelIntent) cmdkernel.Guard {
	if !a.updateCancelValid(v) {
		return invalidLifecycleGuard()
	}
	return v.guard.Clone()
}

// Progress reports and the cancel admission share only this short mutex. The
// worker never holds it during IO; owner queries read copied atomic numbers.
func (a *App) lockUpdateCancellation(v *taskCancelIntent) (func(), error) {
	if v == nil || v.updateCancel == nil {
		return nil, fmt.Errorf("缺少原更新取消合同")
	}
	unlock := func() {}
	if p := v.updateCancel.install; p != nil {
		unlock = p.LockProgress()
	}
	if !a.updateCancelValid(v) {
		unlock()
		return nil, fmt.Errorf("原更新任务或取消阶段已变化")
	}
	return unlock, nil
}
func (a *App) applyUpdateCancelRequest(v *taskCancelIntent, requestID string) {
	p := v.updateCancel
	if p.install != nil {
		a.updates.checkControl.RequestInstallCancel(p.install, requestID)
		v.ref.job.Cancel()
		return
	}
	a.updates.checkControl.RequestCheckCancel(p.check)
	v.ref.job.Stop()
}
func releaseUpdateCancel(v *taskCancelIntent) {
	if p := v.updateCancel; p != nil {
		p.manager = nil
		p.scope = selfupdate.Scope{}
		p.execution = nil
		p.check = nil
		p.install = nil
	}
	v.updateCancel = nil
}
