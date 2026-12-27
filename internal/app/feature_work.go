package app

// Cross-feature coordination. Deliver receipts and background work for admitted executions
// through their guarded task slots.

import (
	"context"
	"errors"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// commandAnswer lets a feature publish into one of its commands. It names the
// slot of the work that has just returned, or none while the command is being
// carried out.
type commandAnswer struct {
	a    *App
	e    *cmdexec.Execution
	slot *cmdexec.Slot
}

func (v commandAnswer) Request() string { return v.e.Result.RequestID }

func (v commandAnswer) Live() bool {
	task := v.a.commands.activeTask
	return v.e.Kernel.CheckContext() && (v.slot == nil || task != nil && task.Execution == v.e && task.Slot == v.slot)
}

func (v commandAnswer) Commit(effects []cmdkernel.Effect, apply func()) error {
	install := func() cmdkernel.StateToken {
		apply()
		return v.a.uiStateToken()
	}
	if v.slot == nil {
		if v.a.commands.activeTask != nil {
			return cmdkernel.ErrClosed
		}
		return v.e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, install)
	}
	if !v.Live() {
		return cmdkernel.ErrClosed
	}
	task := v.a.commands.activeTask
	err := task.Kernel.Commit(v.a.typedTaskGuard(v.e, v.slot, task.Generation), effects, install)
	if err != nil {
		v.a.commandContentFailure(err)
	}
	return err
}

func (v commandAnswer) Report(data any)           { v.e.Result.Data = data }
func (v commandAnswer) Fail(code, message string) { v.e.Fail(code, message) }

func (v commandAnswer) FailContent(code, message string) {
	v.e.Fail(code, message)
	v.a.commandContentFailure(errors.New(message))
}

func (v commandAnswer) FailWork(code, message string) {
	if v.slot != nil {
		v.slot.SetOutcome("error", false, message)
		if task := v.a.commands.activeTask; task != nil && task.Execution == v.e {
			task.Override = "error"
		}
	}
	v.e.Fail(code, message)
}

func (v commandAnswer) Cancel(code, message string) { v.e.Kernel.Cancel(code, message) }

// Background runs work that a feature starts for itself, such as reading what a
// restored window shows. The logs show it under its name, if it has one.
func (h featureHost) Background(name string, slot *cmdexec.Slot, work func(context.Context) (func(), error)) {
	h.a.fileTask(slot, name, work)
}

func (h featureHost) CommandWork() feature.CommandWork { return h }

func (h featureHost) Answer(e *cmdexec.Execution) feature.Answer {
	return commandAnswer{a: h.a, e: e}
}

// Worker runs the work of a feature's command. Its intent says what the results
// still belong to.
func (h featureHost) Worker(e *cmdexec.Execution, slot *cmdexec.Slot) func(feature.Work) {
	return func(w feature.Work) { h.a.runWork(e, slot, w) }
}

func (a *App) runWork(e *cmdexec.Execution, slot *cmdexec.Slot, w feature.Work) {
	policy := cmdkernel.DiscardCanceledRead
	if w.Settles {
		policy = cmdkernel.SettleCanceledTransaction
	}
	resources, location := taskResources{}, w.Location
	if w.Binding != nil {
		resources = taskResources{binding: w.Binding, executor: w.Binding.Executor()}
		if server := resources.executor.SSH; location == "" && server.Host != "" {
			location = server.ID()
		}
	}
	if w.Location != "" {
		if ref, ok := a.catalogLookup(w.Location); ok {
			resources.sourceID = ref.SourceID
		}
	}
	a.runTask(e, a.commands.activeTask, slot, location, w.Name, resources, policy, func(ctx context.Context) (func(), error) {
		publish, err := w.Do(ctx)
		if publish == nil {
			return nil, err
		}
		return func() { publish(commandAnswer{a, e, slot}) }, err
	})
}

// Post returns to the goroutine that owns the application.
func (h featureHost) Post(fn func()) {
	if h.a.uiPost != nil {
		h.a.uiPost(fn)
		return
	}
	h.a.win.Update(fn)
}
