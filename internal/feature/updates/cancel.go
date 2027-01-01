package updates

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/selfupdate"
	"xggit/internal/updatecontrol"
)

// CancelRequest is the arguments of updates.cancel.
type CancelRequest struct {
	TaskToken       string `json:"taskToken,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

// cancel is one command that ends the running check or installation.
type cancel struct {
	h       Host
	manager *selfupdate.Manager
	scope   selfupdate.Scope
	check   *updatecontrol.Check // or
	install *updatecontrol.Install
	task    feature.TaskSummary
	fact    updatecontrol.Fact
	guard   cmdkernel.Guard
}

// The availability check and preparation use the same cancellation target.
// Only preparation keeps it. Apply checks the captured task again.
func (u *Engine) cancellation(h Host) (*cancel, string) {
	t := h.Text
	root, ok := u.task.Root()
	switch {
	case !u.task.Busy || u.task.Cancel == nil:
		return nil, t("当前没有可取消的更新任务")
	case u.control.CancelRequested():
		return nil, t("已请求取消，请等待更新事务结算")
	case !ok:
		return nil, t("缺少原更新执行及任务合同")
	case u.completing():
		return nil, t("正在校验并安装，请稍候…")
	}
	v, err := u.cancelable(h, root)
	if err != nil {
		return nil, t(err.Error())
	}
	return v, ""
}

func prepareCancel(h Host, args CancelRequest) (feature.Intent[Host], error) {
	u := h.Updates()
	v, reason := u.cancellation(h)
	if reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if err := checkProjection(h, args.ProjectionToken); err != nil {
		return nil, err
	}
	if args.TaskToken != "" && args.TaskToken != u.TaskToken(h.Run()) {
		return nil, fmt.Errorf("更新任务已变化，请重新查询")
	}
	return v, nil
}

// cancelable binds the task that root started.
func (u *Engine) cancelable(h Host, root cmdexec.Root) (*cancel, error) {
	if root.RequestID == "" || root.Ended {
		return nil, fmt.Errorf("缺少原更新执行及任务合同")
	}
	v := &cancel{h: h, manager: u.manager, task: feature.TaskSummary{Name: "update-check", Generation: u.task.Seq, ExecutionID: root.RequestID}}
	check, install := u.control.Running()
	switch root.CommandID {
	case CheckCommand:
		if check == nil {
			return nil, fmt.Errorf("缺少原正式检查合同")
		}
		v.check, v.scope = check, check.Scope()
	case InstallCommand:
		if install == nil {
			return nil, fmt.Errorf("缺少原正式安装合同")
		}
		v.install, v.scope, v.task.Name = install, install.Scope(), "update-install"
	default:
		return nil, fmt.Errorf("不是可取消的正式更新任务")
	}
	manager := v.scope.Metadata()
	v.fact = u.control.Fact(manager)
	v.guard = cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "update-cancel:" + root.RequestID, Generation: v.task.Generation}, {Lane: "update-manager:" + v.fact.Target, Generation: manager.Generation}}}
	if !v.valid() {
		return nil, fmt.Errorf("原更新任务已变化，请重新查询")
	}
	return v, nil
}

// valid reports whether the same task runs and can still be canceled.
func (v *cancel) valid() bool {
	u := v.h.Updates()
	root, ok := u.task.Root()
	if v.h.Closing() || v.manager == nil || u.manager != v.manager || !v.scope.Current() || !u.task.Busy || u.task.Cancel == nil || u.task.Seq != v.task.Generation || !ok || root.RequestID != v.task.ExecutionID || !root.Running || u.control.CancelRequested() {
		return false
	}
	check, install := u.control.Running()
	if v.install != nil {
		return u.State.installing && install == v.install && u.control.ValidInstall(facts{v.h, &u.task}, v.install) && !u.completing()
	}
	return !u.State.installing && check == v.check && u.control.ValidCheck(facts{v.h, &u.task}, v.check)
}

func (v *cancel) live() cmdkernel.Guard {
	if !v.valid() {
		return feature.Gone()
	}
	return v.guard.Clone()
}

func (v *cancel) Start(Host) (feature.Start, error) {
	if !v.valid() {
		return feature.Start{}, fmt.Errorf("缺少正式任务取消合同")
	}
	task, tasks, fact := v.task, []feature.TaskSummary{v.task}, v.fact
	target := cmdkernel.Target{Facts: cmdkernel.Facts{feature.TaskFact.Of(&task), feature.TasksFact.Of(&tasks)}}
	CheckFact.Set(&target, &fact)
	return feature.Start{Target: target, Guard: v.guard, Release: func() { v.manager, v.scope, v.check, v.install = nil, selfupdate.Scope{}, nil, nil }}, nil
}

func (v *cancel) Apply(h Host, e *cmdexec.Execution) error {
	if v.install != nil {
		// An installation reports its progress under the same short lock, so
		// its download cannot finish while it is being canceled.
		defer v.install.LockProgress()()
	}
	if !v.valid() {
		return fmt.Errorf("原更新任务或取消阶段已变化")
	}
	requested := func(asked bool) cmdkernel.Target {
		task, fact := v.task, v.fact
		task.Requested = asked
		target := cmdkernel.Target{Facts: cmdkernel.Facts{feature.TaskFact.Of(&task)}}
		CheckFact.Set(&target, &fact)
		return target
	}
	id := h.CommandWork().Answer(e).Request()
	return e.Kernel.CommitGuard(v.guard, v.live(), []cmdkernel.Effect{{Kind: "task.cancel.requested", Before: requested(false), After: requested(true)}}, func() cmdkernel.StateToken {
		u := h.Updates()
		if v.install != nil {
			u.control.RequestInstallCancel(v.install, id)
			u.task.SignalCancel()
		} else {
			u.control.RequestCheckCancel(v.check)
			u.task.Stop()
		}
		return h.StateToken()
	})
}
