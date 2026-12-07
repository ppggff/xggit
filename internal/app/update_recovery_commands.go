package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"xggit/internal/selfupdate"
	"xggit/internal/updateexec"
)

type updateRecoveryIntent struct {
	manager     *selfupdate.Manager
	scope       selfupdate.Scope
	backend     *updateBackend
	transaction selfupdate.Transaction
	beforeKey   string
	generation  uint64
	started     bool
}
type commandKernelRecovery struct {
	Target         string `json:"target"`
	Identity       string `json:"identity"`
	TransactionID  string `json:"transactionId"`
	Version        string `json:"version"`
	Path           string `json:"path"`
	SHA256         string `json:"sha256"`
	Bytes          int64  `json:"bytes"`
	Generation     uint64 `json:"generation"`
	TaskGeneration uint64 `json:"taskGeneration"`
	Started        bool   `json:"started"`
	Accepted       bool   `json:"accepted"`
	ProcessID      int    `json:"processId,omitempty"`
}

func (a *App) resolveUpdateRecovery(args uiCommandArgs) (*auxiliaryIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if reason := a.updateCommandDisabled("updates.recovery.reveal"); reason != "" {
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
	if u.backend == nil || u.backend.revealer == nil || u.backend.revealer.Target() != scope.Metadata().Target {
		return nil, fmt.Errorf("缺少原应用的恢复定位执行器")
	}
	v := &updateRecoveryIntent{manager: u.manager, scope: scope, backend: u.backend, transaction: u.transaction, beforeKey: a.updateProjectionToken(), generation: u.revealJob.seq + 1}
	fact := commandKernelRecovery{Target: scope.Metadata().Target, Identity: scope.Metadata().Identity, TransactionID: v.transaction.ID, Version: v.transaction.Version, Generation: scope.Metadata().Generation, TaskGeneration: v.generation}
	return &auxiliaryIntent{updateRecovery: v, before: commandKernelTarget{Recovery: &fact}, after: commandKernelTarget{Recovery: &fact}}, nil
}
func (a *App) updateRecoveryValid(v *updateRecoveryIntent) bool {
	if v == nil || a.closing || v.manager == nil || a.updates.manager != v.manager || a.updates.backend != v.backend || a.updates.transaction != v.transaction || !v.scope.Current() {
		return false
	}
	if !v.started {
		return !a.updates.revealJob.busy && a.updates.revealJob.seq+1 == v.generation && a.updateProjectionToken() == v.beforeKey
	}
	return a.updates.currentRecovery == v && a.updates.revealJob.seq == v.generation
}
func (a *App) updateRecoveryTaskGuard(v *updateRecoveryIntent, j *job, generation uint64) commandKernelGuard {
	if !a.updateRecoveryValid(v) || !v.started || j != &a.updates.revealJob || generation != v.generation {
		return invalidLifecycleGuard()
	}
	return commandKernelGuard{Requests: []commandKernelRequestFence{{Lane: "update-recovery:" + v.transaction.ID, Generation: generation}, {Lane: "update-manager:" + v.scope.Metadata().Target, Generation: v.scope.Metadata().Generation}}}
}
func (a *App) applyUpdateRecovery(e *uiCommandExecution, v *updateRecoveryIntent) error {
	if e == nil || e.kernel == nil || !e.kernel.checkContext() || e.result.CommandID != "updates.recovery.reveal" || v == nil || v.started || !a.updateRecoveryValid(v) {
		return fmt.Errorf("缺少有效的正式恢复定位合同")
	}
	v.started = true
	a.updates.currentRecovery = v
	manager, scope, transaction, revealer := v.manager, v.scope, v.transaction, v.backend.revealer
	a.runTask(e, a.commands.activeTask, &a.updates.revealJob, "", "reveal-recovery", taskResources{}, settleCanceledTransaction, func(ctx context.Context) (func(), error) {
		var metadata selfupdate.RecoveryMetadata
		var outcome updateexec.RevealResult
		bound, release, err := scope.Bind(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
		bound, cancel := context.WithTimeout(bound, 15*time.Second)
		defer cancel()
		location, err := manager.CaptureRecovery(transaction)
		if err == nil {
			metadata = location.Metadata()
			err = location.Validate()
		}
		if err == nil {
			err = bound.Err()
		}
		if err == nil {
			outcome, err = revealer.RevealRecovery(bound, scope.Metadata().Target, metadata.Path)
		}
		if outcome.Accepted && (!outcome.Started || outcome.ProcessID <= 0 || err != nil) {
			outcome.Accepted = false
			err = errors.Join(err, fmt.Errorf("恢复工具定位执行器返回了矛盾的接收结果"))
		}
		if outcome.Started && outcome.ProcessID <= 0 {
			outcome.Started = false
			err = errors.Join(err, fmt.Errorf("恢复工具定位执行器缺少实际进程身份"))
		}
		if err == nil && !outcome.Accepted {
			err = fmt.Errorf("恢复工具定位请求未被接收")
		}
		// Report any actual launch prefix before cancellation/error settlement.
		return func() { a.publishUpdateRecovery(e, v, metadata, outcome, err) }, err
	})
	return nil
}
func (a *App) publishUpdateRecovery(e *uiCommandExecution, v *updateRecoveryIntent, metadata selfupdate.RecoveryMetadata, outcome updateexec.RevealResult, requestErr error) {
	task := a.commands.activeTask
	if e == nil || !e.kernel.checkContext() || !a.updateRecoveryValid(v) || task == nil || task.execution != e || task.slot != &a.updates.revealJob {
		return
	}
	fact := commandKernelRecovery{Target: v.scope.Metadata().Target, Identity: v.scope.Metadata().Identity, TransactionID: v.transaction.ID, Version: v.transaction.Version, Generation: v.scope.Metadata().Generation, TaskGeneration: v.generation, Path: metadata.Path, SHA256: metadata.SHA256, Bytes: metadata.Bytes, Started: outcome.Started, Accepted: outcome.Accepted, ProcessID: outcome.ProcessID}
	if outcome.Started {
		before := fact
		before.Started = false
		before.Accepted = false
		before.ProcessID = 0
		kind := "update.recovery.reveal.started"
		if outcome.Accepted {
			kind = "update.recovery.reveal.accepted"
		}
		if err := task.kernel.commit(a.updateRecoveryTaskGuard(v, task.slot, task.generation), []commandKernelEffect{{Kind: kind, Before: commandKernelTarget{Recovery: &before}, After: commandKernelTarget{Recovery: &fact}}}, func() UIStateToken { e.result.Data = fact; return a.uiStateToken() }); err != nil {
			a.commandContentFailure(err)
			return
		}
	} else {
		e.result.Data = fact
	}
	if requestErr != nil && !errors.Is(requestErr, context.Canceled) {
		e.fail("update_reveal_failed", requestErr.Error())
	}
}
