package app

import (
	"fmt"

	"xggit/internal/selfupdate"
	"xggit/internal/updatecontrol"
)

type updateCancelTarget struct {
	manager   *selfupdate.Manager
	scope     selfupdate.Scope
	execution *uiCommandExecution
	check     *updatecontrol.Check
	install   *updateInstallIntent
	progress  *updateDownloadProgress
	fact      updatecontrol.Fact
}

func (a *App) updateCancellationPending() bool {
	if p := a.updates.currentInstall; p != nil {
		return p.cancelRequested
	}
	return a.updates.checkControl.CheckCancelRequested()
}
func (a *App) updateCancelToken() string {
	u := &a.updates
	if !u.job.busy || u.job.command == nil || u.job.command.execution == nil {
		return ""
	}
	root := u.job.command.execution
	done, total := a.updateProgressValues()
	return "update-task:" + a.commandRun() + ":" + preferenceKey(struct {
		Execution, Projection             string
		Generation                        uint64
		Installing, Completing, Requested bool
	}{root.result.RequestID, a.updateProjectionToken(), u.job.seq, u.installing, u.installing && total > 0 && done >= total, a.updateCancellationPending()})
}
func (a *App) resolveUpdateCancel(args uiCommandArgs) (*taskCancelIntent, error) {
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
	if u.job.command == nil || u.job.command.execution == nil || u.job.command.kernel == nil || u.job.command.execution.kernel == nil || u.job.command.done || u.job.command.kernel.done {
		return nil, fmt.Errorf("缺少原更新执行及任务合同")
	}
	original := u.job.command.execution
	p := &updateCancelTarget{manager: u.manager, execution: original}
	name := "update-check"
	switch original.result.CommandID {
	case "updates.check":
		if original.auxiliary == nil || !u.checkControl.CurrentCheck(original.auxiliary.updateCheck) {
			return nil, fmt.Errorf("缺少原正式检查合同")
		}
		p.check = original.auxiliary.updateCheck
		p.scope = p.check.Scope()
	case "updates.install":
		if original.auxiliary == nil || original.auxiliary.updateInstall == nil || original.auxiliary.updateInstall != u.currentInstall {
			return nil, fmt.Errorf("缺少原正式安装合同")
		}
		p.install = original.auxiliary.updateInstall
		p.scope = p.install.scope
		p.progress = p.install.progress
		name = "update-install"
	default:
		return nil, fmt.Errorf("不是可取消的正式更新任务")
	}
	p.fact = u.checkControl.Fact(p.scope.Metadata())
	v := &taskCancelIntent{updateCancel: p, ref: commandJobRef{job: &u.job, name: name}, generation: u.job.seq}
	v.guard = commandKernelGuard{Requests: []commandKernelRequestFence{{Lane: "update-cancel:" + original.result.RequestID, Generation: v.generation}, {Lane: "update-manager:" + p.fact.Target, Generation: p.scope.Metadata().Generation}}}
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
	command := u.job.command
	if p.manager == nil || u.manager != p.manager || !p.scope.Current() || !u.job.busy || u.job.cancel == nil || u.job.seq != v.generation || command == nil || command.kernel == nil || command.done || command.kernel.done || command.execution != p.execution || p.execution == nil || p.execution.kernel == nil || !p.execution.kernel.running() || p.execution.kernel.ctx.Err() != nil || a.updateCancellationPending() {
		return false
	}
	if p.check != nil && p.install == nil {
		return v.ref.name == "update-check" && !u.installing && u.checkControl.CurrentCheck(p.check) && a.updateCheckValid(p.check)
	}
	if p.install != nil && p.check == nil {
		done, total := a.updateProgressValues()
		return v.ref.name == "update-install" && u.installing && p.progress != nil && p.progress == p.install.progress && a.updateInstallValid(p.install) && !(total > 0 && done >= total)
	}
	return false
}
func (a *App) updateCancelGuard(v *taskCancelIntent) commandKernelGuard {
	if !a.updateCancelValid(v) {
		return invalidLifecycleGuard()
	}
	return v.guard.clone()
}

// Progress reports and the cancel admission share only this short mutex. The
// worker never holds it during IO; owner queries read copied atomic numbers.
func (a *App) lockUpdateCancellation(v *taskCancelIntent) (func(), error) {
	if v == nil || v.updateCancel == nil {
		return nil, fmt.Errorf("缺少原更新取消合同")
	}
	unlock := func() {}
	if p := v.updateCancel.progress; p != nil {
		p.mu.Lock()
		unlock = p.mu.Unlock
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
		p.install.cancelRequested = true
		p.install.cancelRequestID = requestID
		v.ref.job.cancel()
		return
	}
	a.updates.checkControl.RequestCheckCancel(p.check)
	v.ref.job.stop()
}
func releaseUpdateCancel(v *taskCancelIntent) {
	if p := v.updateCancel; p != nil {
		p.manager = nil
		p.scope = selfupdate.Scope{}
		p.execution = nil
		p.check = nil
		p.install = nil
		p.progress = nil
	}
	v.updateCancel = nil
}
