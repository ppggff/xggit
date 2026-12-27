package app

import (
	"context"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func (a *App) newAuxiliaryExecution(result cmdexec.Result, v *auxiliaryIntent) (*cmdexec.Execution, error) {
	plan, err := a.beginAuxiliary(v)
	if err != nil {
		return nil, err
	}
	start := cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: plan.Target, Guard: plan.Guard}
	k, err := cmdkernel.New(context.Background(), start)
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = plan.Release
	return e, nil
}
