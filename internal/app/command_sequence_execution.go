package app

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

func (a *App) rememberCommandExecution(e *cmdexec.Execution) {
	a.commands.admission++
	e.Admission = a.commands.admission
	r := &a.commands
	if r.executions == nil {
		r.executions = map[string]*cmdexec.Execution{}
	}
	r.executions[e.Result.RequestID] = e
	r.order = append(r.order, e.Result.RequestID)
	for len(r.order) > 100 {
		removed := false
		for i, id := range r.order {
			if old := r.executions[id]; old != nil && !old.Kernel.Running() {
				delete(r.executions, id)
				r.order = append(r.order[:i], r.order[i+1:]...)
				removed = true
				break
			}
		}
		if !removed {
			break
		}
	}
}
func (a *App) executeUserSequence(req UICommandRequest, result cmdexec.Result) cmdexec.Result {
	reject := func(code string, err error) cmdexec.Result {
		result.Status = "rejected"
		result.Error = &cmdkernel.Error{Code: code, Message: a.definitionIssueText(err.Error())}
		return result
	}
	if a.closing {
		return reject("unavailable", fmt.Errorf("应用正在关闭"))
	}
	if len(a.commands.sequences.live) >= sequenceLiveLimit {
		return reject("unavailable", fmt.Errorf("同时运行的组合已达 4 项"))
	}
	plan, err := a.freezeSequence(req.ID)
	if err != nil {
		return reject("unavailable", err)
	}
	inputs, err := sequenceInputs(plan.definitions[req.ID], req.Arguments)
	if err != nil {
		return reject("invalid_arguments", err)
	}
	if plan.definitions[req.ID].Undo == "group" {
		if err := reversibleSequencePlan(plan); err != nil {
			return reject("unavailable", err)
		}
	}
	return a.startSequencePlan(req, result, plan, plan.definitions[req.ID], inputs)
}
func (a *App) startSequencePlan(req UICommandRequest, result cmdexec.Result, plan *sequencePlan, root *userCommandDefinition, inputs map[string]json.RawMessage) cmdexec.Result {
	reject := func(code string, err error) cmdexec.Result {
		result.Status = "rejected"
		result.Error = &cmdkernel.Error{Code: code, Message: a.tr(err.Error())}
		return result
	}
	if a.closing || len(a.commands.sequences.live) >= sequenceLiveLimit {
		return reject("unavailable", fmt.Errorf("组合执行当前不可用"))
	}
	r := &commandSequenceRun{plan: plan, sources: map[*session]*sequenceSource{}, pages: map[*page]uint64{}, waitingIndex: -1,
		view: UISequenceRun{RequestID: result.RequestID, DefinitionID: root.ID, Name: root.Name, Revision: root.Revision, Status: "accepted", Started: time.Now(), Total: plan.leaves, Definitions: map[string]uint64{}, Steps: []UISequenceStep{}}}
	if root.Undo == "group" {
		r.groupOwner = a.current()
	}
	if plan.replay != nil {
		r.view.Mode = "undo"
		if plan.redo {
			r.view.Mode = "redo"
		}
	}
	r.invocationSource = commandSource(req.Source)
	for id, d := range plan.definitions {
		r.view.Definitions[id] = d.Revision
	}
	for _, s := range a.sessions.All() {
		if s.repo == nil {
			continue
		}
		if s.current() != nil {
			a.historyOwnerGuard(s, s.current())
		}
		r.sources[s] = &sequenceSource{owner: s, page: s.current(), epoch: s.commandEpoch, executor: a.executionForLocation(s.repo.Location())}
		for _, p := range s.pages.All() {
			a.historyOwnerGuard(s, p)
			r.pages[p] = p.commandInstance
		}
		for _, p := range s.workPages {
			if p != nil {
				a.historyOwnerGuard(s, p)
				r.pages[p] = p.commandInstance
			}
		}
	}
	r.owner = a.current()
	if r.owner != nil {
		r.page = r.owner.current()
		if r.page != nil {
			r.pageInstance = r.page.commandInstance
		}
	}
	result.Status = "accepted"
	result.RootRequestID = result.RequestID
	frame, err := a.newSequenceFrame(r, root, inputs, result, -1)
	if err != nil {
		return reject("execution_unavailable", err)
	}
	r.stack = append(r.stack, frame)
	r.view.ActionID = frame.execution.Result.ActionID
	if a.commands.sequences.live == nil {
		a.commands.sequences.live = map[string]*commandSequenceRun{}
	}
	a.commands.sequences.live[result.RequestID] = r
	prior := a.commands.active
	a.commands.active = frame.execution
	a.coordinatePanelClose(frame.execution, "command-library")
	a.coordinatePanelClose(frame.execution, "navigator")
	a.commands.active = prior
	a.driveSequence(r)
	return executionResult(frame.execution)
}
func (a *App) newSequenceFrame(r *commandSequenceRun, d *userCommandDefinition, inputs map[string]json.RawMessage, result cmdexec.Result, parentStep int) (*sequenceFrame, error) {
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID})
	if err != nil {
		return nil, err
	}
	resultContract := contract(availableUserSequence, stateDefinitions, feature.ResultSequence).info().Result
	k.EffectContract = &resultContract
	e := cmdexec.New(result, k, r)
	anchor, err := e.Kernel.BeginTask("sequence", cmdkernel.Guard{}, true)
	if err != nil {
		return nil, err
	}
	e.Kernel.FinishBody(nil)
	label := d.Name
	if r.view.Mode != "" {
		label = a.tr(map[string]string{"undo": "撤销", "redo": "重做"}[r.view.Mode]) + " · " + label
	}
	rawInputs, _ := sequenceJSON(inputs)
	source := "composite"
	if parentStep < 0 {
		source = r.invocationSource
	}
	a.prepareCommandInvocation(e, "command-sequence", r.owner)
	a.beginCommandRecord(e, "command-sequence", label, r.owner, UICommandRequest{ID: result.CommandID, Source: source, Arguments: rawInputs}, d.Revision)
	a.captureExecutionReceipts(e)
	a.rememberCommandExecution(e)
	return &sequenceFrame{definition: d, execution: e, anchor: anchor, inputs: inputs, results: map[string]UISequenceStep{}, parentStep: parentStep}, nil
}
func (a *App) scheduleSequence(r *commandSequenceRun) {
	if r.stopped || r.queued {
		return
	}
	r.queued = true
	fn := func() {
		r.queued = false
		if !r.stopped {
			a.driveSequence(r)
		}
	}
	if a.uiPost != nil {
		a.uiPost(fn)
	} else if a.win != nil {
		a.win.Update(fn)
	} else {
		fn()
	}
}
func (a *App) driveSequence(r *commandSequenceRun) {
	if r.stopped || r.driving {
		return
	}
	r.driving = true
	defer func() { r.driving = false }()
	for !r.stopped {
		if a.closing {
			a.stopSequence(r, "interrupted", &cmdkernel.Error{Code: "app_closed", Message: "application closed"})
			return
		}
		if r.active != nil {
			if r.active.Kernel.Running() {
				return
			}
			result := executionResult(r.active)
			r.active = nil
			if result.CommittedToken != nil && r.plan.replay == nil {
				for _, f := range r.stack {
					token := *result.CommittedToken
					f.execution.Result.CommittedToken = &token
					f.execution.Result.AfterToken = token
				}
			}
			step := &r.view.Steps[r.waitingIndex]
			step.Status = result.Status
			step.RequestID = result.RequestID
			step.Error = cmdkernel.CloneError(result.Error)
			step.Effect = sequenceStepHasEffects(r, result)
			step.Outputs = sequenceOutputs(result)
			frame := r.stack[len(r.stack)-1]
			frame.results[step.StepID] = *step
			frame.effect = frame.effect || step.Effect
			r.view.HasEffects = r.view.HasEffects || step.Effect
			if result.Status != "completed" {
				cause := "failed"
				if result.Status == "canceled" {
					cause = "canceled"
				}
				a.stopSequence(r, cause, result.Error)
				return
			}
			r.view.Completed++
			frame.index++
		}
		frame := r.stack[len(r.stack)-1]
		if frame.index == len(frame.definition.Steps) {
			a.finishSequenceFrame(r, frame, "completed", nil)
			r.stack = r.stack[:len(r.stack)-1]
			if len(r.stack) == 0 {
				a.finishSequenceRun(r, "completed", nil)
				return
			}
			parent := r.stack[len(r.stack)-1]
			item := &r.view.Steps[frame.parentStep]
			item.Status = "completed"
			item.Effect = frame.effect
			last := frame.results[frame.definition.Steps[len(frame.definition.Steps)-1].ID]
			item.Outputs = maps.Clone(last.Outputs)
			if item.Outputs == nil {
				item.Outputs = map[string]string{}
			}
			item.Outputs["requestId"], item.Outputs["commandId"], item.Outputs["status"], item.Outputs["actionId"] = frame.execution.Result.RequestID, frame.definition.ID, "completed", frame.execution.Result.ActionID
			parent.results[item.StepID] = *item
			parent.effect = parent.effect || frame.effect
			parent.index++
			continue
		}
		step := frame.definition.Steps[frame.index]
		raw, err := sequenceArguments(frame, step)
		idx := len(r.view.Steps)
		r.view.Steps = append(r.view.Steps, UISequenceStep{StepID: step.ID, ParentID: frame.execution.Result.RequestID, CommandID: step.Command, Status: "accepted"})
		if err != nil {
			r.view.Steps[idx].Status = "rejected"
			r.view.Steps[idx].Error = &cmdkernel.Error{Code: "invalid_arguments", Message: err.Error()}
			a.stopSequence(r, "failed", r.view.Steps[idx].Error)
			return
		}
		if definition := r.plan.definitions[step.Command]; definition != nil {
			inputs, err := sequenceInputs(definition, raw)
			if err != nil {
				r.view.Steps[idx].Status = "rejected"
				a.stopSequence(r, "failed", &cmdkernel.Error{Code: "invalid_arguments", Message: err.Error()})
				return
			}
			state := a.UIState()
			result := cmdexec.Result{Version: UICommandSchema, RequestID: newCommandRequestID(), ParentRequestID: frame.execution.Result.RequestID, RootRequestID: r.view.RequestID, StepID: step.ID, CommandID: step.Command, Status: "accepted", BeforeToken: state.Token, AfterToken: state.Token, OriginContext: commandOrigin(state)}
			child, err := a.newSequenceFrame(r, definition, inputs, result, idx)
			if err != nil {
				a.stopSequence(r, "failed", &cmdkernel.Error{Code: "execution_unavailable", Message: err.Error()})
				return
			}
			r.view.Steps[idx].RequestID = result.RequestID
			r.view.Steps[idx].Revision = definition.Revision
			r.stack = append(r.stack, child)
			continue
		}
		result := a.executeSequenceLeaf(r, frame, step, raw)
		r.view.Steps[idx].RequestID = result.RequestID
		r.view.Steps[idx].Effect = sequenceStepHasEffects(r, result)
		if result.Status == "rejected" {
			r.view.Steps[idx].Status = result.Status
			r.view.Steps[idx].Error = cmdkernel.CloneError(result.Error)
			a.stopSequence(r, "failed", result.Error)
			return
		}
		child := a.commands.executions[result.RequestID]
		if child == nil {
			a.stopSequence(r, "failed", &cmdkernel.Error{Code: "execution_missing", Message: "step execution was not retained"})
			return
		}
		r.active, r.waitingIndex = child, idx
		if child.Kernel.Running() {
			prior := child.Kernel.OnTerminal
			child.Kernel.OnTerminal = func() {
				if prior != nil {
					prior()
				}
				a.scheduleSequence(r)
			}
			return
		}
	}
}
func (a *App) executeSequenceLeaf(r *commandSequenceRun, frame *sequenceFrame, step definitionStep, raw json.RawMessage) cmdexec.Result {
	if err := a.checkSequenceInverse(r, frame.index); err != nil {
		return cmdexec.Result{RequestID: newCommandRequestID(), CommandID: step.Command, Status: "rejected", Error: &cmdkernel.Error{Code: "undo_changed", Message: a.tr(err.Error())}}
	}
	def, _ := findCommand(step.Command)
	var values map[string]json.RawMessage
	_ = json.Unmarshal(raw, &values)
	owner, p, err := a.sequenceLeafOwner(r, def, values)
	if err == nil && r.groupOwner != nil && step.Command == "history.search" {
		var kind string
		_ = json.Unmarshal(values["kind"], &kind)
		if kind != "message" && kind != "author" && kind != "committer" && kind != "pickaxe" {
			err = fmt.Errorf("可逆搜索必须明确指定筛选类型")
		}
	}
	if err == nil && r.groupOwner != nil && owner != nil && owner != r.groupOwner {
		err = fmt.Errorf("可逆组合只能操作同一仓库")
	}
	if err != nil {
		return cmdexec.Result{RequestID: newCommandRequestID(), CommandID: step.Command, Status: "rejected", Error: &cmdkernel.Error{Code: "context_changed", Message: a.tr(err.Error())}}
	}
	raw, _ = sequenceJSON(values)
	priorCommand, priorTask := a.commands.active, a.commands.activeTask
	priorExecutor, priorBinding, priorSource := a.taskExecutor, a.taskBinding, a.taskSourceID
	a.commands.active, a.commands.activeTask = nil, nil
	defer func() {
		a.commands.active, a.commands.activeTask = priorCommand, priorTask
		a.taskExecutor, a.taskBinding, a.taskSourceID = priorExecutor, priorBinding, priorSource
	}()
	if owner != nil {
		source := r.sources[owner]
		if source.binding == nil {
			source.binding, err = a.bindingForTask(source.executor)
			if err != nil {
				return cmdexec.Result{RequestID: newCommandRequestID(), CommandID: step.Command, Status: "rejected", Error: &cmdkernel.Error{Code: "execution_unavailable", Message: err.Error()}}
			}
		}
		a.taskExecutor, a.taskBinding, a.taskSourceID = &source.executor, source.binding, a.historyOwner(owner, p).SourceID
	} else {
		a.taskExecutor, a.taskBinding, a.taskSourceID = nil, nil, ""
	}
	return a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: step.Command, Arguments: raw, Source: "composite", sequence: &sequenceInvocation{run: r, parent: frame.execution.Result.RequestID, root: r.view.RequestID, step: step.ID}})
}
func (a *App) finishSequenceFrame(r *commandSequenceRun, f *sequenceFrame, status string, reason *cmdkernel.Error) {
	if !f.execution.Kernel.Running() {
		return
	}
	if f.parentStep >= 0 {
		view := cloneSequenceRun(r.view)
		view.RequestID, view.DefinitionID, view.Name, view.Revision = f.execution.Result.RequestID, f.definition.ID, f.definition.Name, f.definition.Revision
		view.Status, view.Cause, view.HasEffects, view.Error = status, "", f.effect, cmdkernel.CloneError(reason)
		if status != "completed" {
			view.Cause = r.view.Cause
			if view.Cause == "" {
				view.Cause = "failed"
			}
		}
		view.ActionID, view.Finished = f.execution.Result.ActionID, time.Now()
		view.Steps = nil
		view.Definitions = map[string]uint64{f.definition.ID: f.definition.Revision}
		view.Total, view.Completed = sequenceDefinitionLeaves(r.plan, f.definition.ID), 0
		parents := map[string]bool{f.execution.Result.RequestID: true}
		for _, step := range r.view.Steps {
			if parents[step.ParentID] {
				view.Steps = append(view.Steps, step)
				parents[step.RequestID] = true
				if d := r.plan.definitions[step.CommandID]; d != nil {
					view.Definitions[d.ID] = d.Revision
				} else {
					if step.Status == "completed" {
						view.Completed++
					}
				}
			}
		}
		f.execution.Result.Data = cloneSequenceRun(view)
	} else {
		view := cloneSequenceRun(r.view)
		view.Status, view.HasEffects, view.Error = status, f.effect, cmdkernel.CloneError(reason)
		view.Finished = time.Now()
		f.execution.Result.Data = view
	}
	taskStatus := "ok"
	if status != "completed" {
		taskStatus = "failed"
		if status == "canceled" || status == "interrupted" {
			taskStatus = "canceled"
		}
	}
	f.anchor.Close(taskStatus)
	f.execution.Kernel.Pending = 0
	f.execution.Kernel.Terminate(status, reason)

}
func (a *App) stopSequence(r *commandSequenceRun, cause string, reason *cmdkernel.Error) {
	if r == nil || r.stopped {
		return
	}
	r.stopped = true
	r.view.Cause = cause
	if reason == nil {
		reason = &cmdkernel.Error{Code: cause, Message: cause}
	}
	if r.active != nil {
		child := r.active
		for _, ref := range a.commandJobRefs() {
			if ref.job.Command != nil && ref.job.Command.Execution == child {
				ref.job.Stop()
			}
		}
		child.Kernel.Cancel(cause, reason.Message)
		if r.waitingIndex >= 0 {
			item := &r.view.Steps[r.waitingIndex]
			result := executionResult(child)
			item.Status = result.Status
			item.Error = cmdkernel.CloneError(result.Error)
			item.Effect = sequenceStepHasEffects(r, result)
			r.view.HasEffects = r.view.HasEffects || item.Effect
			if len(r.stack) > 0 {
				r.stack[len(r.stack)-1].effect = r.stack[len(r.stack)-1].effect || item.Effect
			}
		}
	}
	status := cause
	if cause == "failed" || cause == "canceled" {
		if r.view.HasEffects {
			status = "partial"
		}
	}
	effects := false
	for i := len(r.stack) - 1; i >= 0; i-- {
		f := r.stack[i]
		effects = effects || f.effect
		f.effect = effects
		frameStatus := cause
		if effects && (cause == "failed" || cause == "canceled") {
			frameStatus = "partial"
		}
		a.finishSequenceFrame(r, f, frameStatus, reason)
		if f.parentStep >= 0 {
			item := &r.view.Steps[f.parentStep]
			item.Status = frameStatus
			item.Error = cmdkernel.CloneError(reason)
			item.Effect = effects
		}
	}
	a.finishSequenceRun(r, status, reason)
}
func (a *App) finishSequenceRun(r *commandSequenceRun, status string, reason *cmdkernel.Error) {
	if status != "interrupted" {
		a.sealSequenceUndo(r)
	}
	r.stopped = true
	r.view.Status = status
	r.view.Error = cmdkernel.CloneError(reason)
	r.view.Finished = time.Now()
	delete(a.commands.sequences.live, r.view.RequestID)
	a.commands.sequences.history = append(a.commands.sequences.history, cloneSequenceRun(r.view))
	if len(a.commands.sequences.history) > sequenceHistoryLimit {
		a.commands.sequences.history = slices.Clone(a.commands.sequences.history[len(a.commands.sequences.history)-sequenceHistoryLimit:])
	}
	r.plan, r.sources, r.pages, r.stack, r.active = nil, nil, nil, nil, nil
	r.owner, r.page = nil, nil
	r.groupOwner, r.groupEntries = nil, nil
}
