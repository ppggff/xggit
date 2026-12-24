package app

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/updatecontrol"
)

var recoveryFact = cmdkernel.NewFact[updatecontrol.RevealFact](50, "recovery")

func (a *App) resolveUpdateRecovery(args cmdexec.Args) (*auxiliaryIntent, error) {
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
	return &auxiliaryIntent{updateRecovery: v, before: cmdkernel.Target{Facts: cmdkernel.Facts{recoveryFact.Of(&fact)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{recoveryFact.Of(&fact)}}}, nil
}
func (a *App) updateRecoveryValid(v *updatecontrol.Reveal) bool {
	return a.updates.revealControl.ValidReveal(updateHost{a, &a.updates.revealJob}, v)
}
func (a *App) updateRecoveryTaskGuard(v *updatecontrol.Reveal, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	if !a.updateRecoveryValid(v) || j != &a.updates.revealJob || !v.Owns(generation) {
		return invalidLifecycleGuard()
	}
	manager := v.Scope().Metadata()
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "update-recovery:" + v.TransactionID(), Generation: generation}, {Lane: "update-manager:" + manager.Target, Generation: manager.Generation}}}
}
func (a *App) applyUpdateRecovery(e *cmdexec.Execution, v *updatecontrol.Reveal) error {
	if e == nil || e.Kernel == nil || !e.Kernel.CheckContext() || e.Result.CommandID != "updates.recovery.reveal" {
		return fmt.Errorf("缺少有效的正式恢复定位合同")
	}
	return a.updates.revealControl.ApplyReveal(updateRevealHost{updateHost{a, &a.updates.revealJob}, e, v}, v)
}

// updateRevealHost runs one admitted reveal in the recovery task slot. The
// request may already have reached the system when its task is canceled, so the
// returned outcome settles it.
type updateRevealHost struct {
	updateHost
	e      *cmdexec.Execution
	reveal *updatecontrol.Reveal
}

func (h updateRevealHost) Start(work func(context.Context) (func(updatecontrol.Run[updatecontrol.RevealFact, updatecontrol.RevealFact]), error)) {
	a, e := h.a, h.e
	run := updateRun[updatecontrol.RevealFact, updatecontrol.RevealFact]{
		updateHost: h.updateHost, e: e,
		guard: func(j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
			return a.updateRecoveryTaskGuard(h.reveal, j, generation)
		},
		target: func(fact *updatecontrol.RevealFact) cmdkernel.Target {
			return cmdkernel.Target{Facts: cmdkernel.Facts{recoveryFact.Of(fact)}}
		},
	}
	a.runTask(e, a.commands.activeTask, h.slot, "", "reveal-recovery", taskResources{}, cmdkernel.SettleCanceledTransaction, func(ctx context.Context) (func(), error) {
		publish, err := work(ctx)
		if publish == nil {
			return nil, err
		}
		return func() { publish(run) }, err
	})
}
