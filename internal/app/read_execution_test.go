package app

import (
	"context"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func (a *App) newReadLifecycleExecution(result cmdexec.Result, v *readLifecycleIntent) (*cmdexec.Execution, error) {
	w, err := a.beginReadLifecycle(v)
	if err != nil {
		return nil, err
	}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: w.Target, Guard: w.Guard, Binding: w.Binding})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = w.Release
	return e, nil
}
