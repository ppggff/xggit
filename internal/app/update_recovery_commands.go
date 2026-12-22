package app

import (
	"context"
	"fmt"

	"xggit/internal/updatecontrol"
)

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
	v, err := a.updates.revealControl.PrepareReveal(updateHost{a, &a.updates.revealJob})
	if err != nil {
		return nil, err
	}
	fact := v.Fact()
	return &auxiliaryIntent{updateRecovery: v, before: commandKernelTarget{Recovery: &fact}, after: commandKernelTarget{Recovery: &fact}}, nil
}
func (a *App) updateRecoveryValid(v *updatecontrol.Reveal) bool {
	return a.updates.revealControl.ValidReveal(updateHost{a, &a.updates.revealJob}, v)
}
func (a *App) updateRecoveryTaskGuard(v *updatecontrol.Reveal, j *job, generation uint64) commandKernelGuard {
	if !a.updateRecoveryValid(v) || j != &a.updates.revealJob || !v.Owns(generation) {
		return invalidLifecycleGuard()
	}
	manager := v.Scope().Metadata()
	return commandKernelGuard{Requests: []commandKernelRequestFence{{Lane: "update-recovery:" + v.TransactionID(), Generation: generation}, {Lane: "update-manager:" + manager.Target, Generation: manager.Generation}}}
}
func (a *App) applyUpdateRecovery(e *uiCommandExecution, v *updatecontrol.Reveal) error {
	if e == nil || e.kernel == nil || !e.kernel.checkContext() || e.result.CommandID != "updates.recovery.reveal" {
		return fmt.Errorf("缺少有效的正式恢复定位合同")
	}
	return a.updates.revealControl.ApplyReveal(updateRevealHost{updateHost{a, &a.updates.revealJob}, e, v}, v)
}

// updateRevealHost runs one admitted reveal in the recovery task slot. The
// request may already have reached the system when its task is canceled, so the
// returned outcome settles it.
type updateRevealHost struct {
	updateHost
	e      *uiCommandExecution
	reveal *updatecontrol.Reveal
}

func (h updateRevealHost) Start(work func(context.Context) (func(updatecontrol.Run[updatecontrol.RevealFact, updatecontrol.RevealFact]), error)) {
	a, e := h.a, h.e
	run := updateRun[updatecontrol.RevealFact, updatecontrol.RevealFact]{
		updateHost: h.updateHost, e: e,
		guard: func(j *job, generation uint64) commandKernelGuard {
			return a.updateRecoveryTaskGuard(h.reveal, j, generation)
		},
		target: func(fact *updatecontrol.RevealFact) commandKernelTarget { return commandKernelTarget{Recovery: fact} },
	}
	a.runTask(e, a.commands.activeTask, h.slot, "", "reveal-recovery", taskResources{}, settleCanceledTransaction, func(ctx context.Context) (func(), error) {
		publish, err := work(ctx)
		if publish == nil {
			return nil, err
		}
		return func() { publish(run) }, err
	})
}
