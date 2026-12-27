package app

// Cross-feature coordination. Coordinate restart tasks with active undos, saved settings and
// a guarded workspace checkpoint.

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/feature/restart"
)

// restartHost serves the restart of this application.
type restartHost struct{ featureHost }

func (a *App) restartHost() restartHost { return restartHost{featureHost{a}} }

func (h restartHost) Restarts() *restart.Controller { return &h.a.restarts }

func (h restartHost) Environment() restart.Environment {
	a := h.a
	directory, err := filepath.Abs(filepath.Dir(prefPath()))
	if err != nil {
		directory = ""
	}
	v := restart.Environment{Window: a.win != nil || a.uiPost != nil, StateDir: directory, Workspace: a.openWorkspace(), Update: restart.Update{
		Manager: a.updates.Manager(), Transaction: a.updates.State.Transaction(), Armed: a.updates.State.SwapArmed(), Installing: a.updates.InstallRunning(), Confirming: a.updates.Confirming(),
	}}
	if a.resume != nil {
		v.ResumeToken = a.resume.resumeToken
	}
	return v
}

func (h restartHost) EndUndos() int {
	ended := 0
	for _, s := range h.a.sessions.All() {
		if s.undoRun.cancel != nil {
			s.undoRun.cancel()
			ended++
		}
	}
	return ended
}

func (h restartHost) Checkpoint(token string) error {
	previous := h.a.resume.replaceResumeToken(token)
	err := h.a.checkpoint(true)
	if err != nil {
		h.a.resume.replaceResumeToken(previous)
	}
	return err
}

func (h restartHost) SaveSettings() error { return h.a.persistPrefs(h.a.prefs) }

func (h restartHost) Task(e *cmdexec.Execution) restart.Task {
	return &restartTask{commandAnswer: commandAnswer{a: h.a, e: e}, ctx: e.Kernel.Ctx}
}

// restartTask runs a command without a slot, because it outlives the windows
// and everything else that stops when the application closes.
type restartTask struct {
	commandAnswer
	ctx   context.Context
	task  *cmdexec.Task
	trace func(string, int)
}

func (t *restartTask) Begin(lane string, generation uint64, location string) error {
	guard := cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: lane, Generation: generation}}}
	task, err := t.e.Kernel.BeginTask("restart", guard, true)
	if err != nil {
		return err
	}
	ctx, finish := diagnostic.Default.Begin(diagnostic.WithAction(t.ctx, t.e.Result.ActionID), "", "app", "restart")
	t.trace = finish
	run, trace := diagnostic.Identity(ctx)
	index := len(t.e.Result.Tasks)
	t.e.Result.Tasks = append(t.e.Result.Tasks, cmdexec.TaskState{ExecutionID: t.e.Result.RequestID, ExecutionTaskID: task.State.ID, Kind: "restart", Location: location, Run: run, ID: trace, Generation: generation, Status: "running"})
	t.task = &cmdexec.Task{Execution: t.e, Kernel: task, Index: index, Kind: "restart", Generation: generation}
	t.a.observeCommandTask(t.e, task.State.ID, "restart", run, trace)
	return nil
}

func (t *restartTask) Commit(effects []cmdkernel.Effect, apply func()) error {
	if t.task == nil {
		return fmt.Errorf("原重启执行已失效")
	}
	return t.task.Kernel.Commit(t.a.typedTaskGuard(t.e, nil, t.task.Generation), effects, func() cmdkernel.StateToken {
		apply()
		return t.a.uiStateToken()
	})
}

func (t *restartTask) Running() bool            { return t.e.Kernel.Running() }
func (t *restartTask) Context() context.Context { return t.ctx }

func (t *restartTask) Finish(code string, err error) {
	result, status := "ok", 0
	if err != nil {
		if errors.Is(err, context.Canceled) {
			result, status = "canceled", -1
		} else {
			t.e.Fail(code, err.Error())
			result, status = "error", 1
		}
		if !t.a.closing {
			t.a.reportError(err.Error())
		}
	}
	t.endTrace(result, status)
	if t.task != nil {
		t.task.Finish(result)
	} else {
		t.e.Kernel.FinishBody(err)
	}
}

func (t *restartTask) endTrace(result string, status int) {
	if finish := t.trace; finish != nil {
		t.trace = nil
		finish(result, status)
	}
}

func (t *restartTask) Close() {
	t.endTrace("canceled", -1)
	t.e.Result.AfterToken = t.a.uiStateToken()
}

// prepareApplicationClose saves everything before the window may close.
func (a *App) prepareApplicationClose() error {
	if a.collaboration.local.Count() > 0 {
		return fmt.Errorf("讨论草稿尚未保存，请重试或明确丢弃")
	}
	if err := a.restarts.Closable(a.restartHost()); err != nil {
		return err
	}
	if a.resume == nil || a.resume.blocked {
		return nil
	}
	err := a.checkpoint(true)
	if err == nil {
		err = a.persistPrefs(a.prefs)
	}
	return a.restarts.Saved(err)
}
