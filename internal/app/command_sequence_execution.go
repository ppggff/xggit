package app

// Cross-feature coordination. Run each frozen step under the original execution and task
// barriers.

import (
	"encoding/json"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/operations"
	"xggit/internal/feature/sequence"
	"xggit/internal/operation"
)

func (a *App) executeUserSequence(req UICommandRequest, result cmdexec.Result) cmdexec.Result {
	prepared, failure := a.sequenceAdmission().Prepare(req.ID, req.Arguments)
	if failure != nil {
		result.Status = "rejected"
		result.Error = &cmdkernel.Error{Code: failure.Code, Message: a.commandWindow().IssueText(failure.Message)}
		return result
	}
	return a.startSequencePlan(req, result, &sequencePlan{prepared: prepared})
}

func (a *App) startSequencePlan(req UICommandRequest, result cmdexec.Result, plan *sequencePlan) cmdexec.Result {
	reject := func(code string, err error) cmdexec.Result {
		result.Status = "rejected"
		result.Error = &cmdkernel.Error{Code: code, Message: a.tr(err.Error())}
		return result
	}
	driver, err := plan.prepared.NewDriver(result.RequestID, operations.CommandSource(req.Source), a.closing, len(a.sequences.live))
	if err != nil {
		return reject("unavailable", err)
	}
	r := &commandSequenceRun{driver: driver, sources: map[*session]*sequenceSource{}, pages: map[*page]uint64{}, inverse: plan.replay, redo: plan.redo, report: req.capturedReport()}
	if plan.prepared.Grouped() {
		r.groupOwner = a.current()
	}
	for _, s := range a.sessions.All() {
		if s.repo == nil {
			continue
		}
		if s.current() != nil {
			a.historyOwnerGuard(s, s.current())
		}
		r.sources[s] = &sequenceSource{owner: s, page: s.current(), epoch: s.commandEpoch, source: cmdexec.CaptureSource(a.executionForLocation(s.repo.Location()))}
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
	}
	result.Status = "accepted"
	result.RootRequestID = result.RequestID
	host := sequenceBridge{a, r}
	err = driver.Start(host, plan.prepared, result)
	if err != nil {
		return reject("execution_unavailable", err)
	}
	if a.sequences.live == nil {
		a.sequences.live = map[string]*commandSequenceRun{}
	}
	a.sequences.live[result.RequestID] = r
	root := r.barriers[0].execution
	a.closeSequencePanels(root)
	driver.Drive(host)
	return executionResult(root)
}

// sequenceBridge is bound to one invocation. The sequence owns the stack,
// while the command registry and live tasks remain with this window.
type sequenceBridge struct {
	a *App
	r *commandSequenceRun
}

func (h sequenceBridge) Closing() bool { return h.a.closing }
func (h sequenceBridge) Observe() sequence.Observation {
	state := h.a.UIState()
	return sequence.Observation{Version: UICommandSchema, RequestID: operation.Token(), Token: state.Token, Origin: commandOrigin(&state)}
}
func (h sequenceBridge) OpenFrame(result cmdexec.Result, call sequence.Invocation) (string, error) {
	if call.Prefix != "" {
		call.Label = h.a.tr(call.Prefix) + " · " + call.Label
	}
	e, anchor, err := h.a.newSequenceFrame(h.r, result, call)
	if err != nil {
		return "", err
	}
	h.r.barriers = append(h.r.barriers, sequenceBarrier{e, anchor})
	return e.Result.ActionID, nil
}
func (a *App) newSequenceFrame(r *commandSequenceRun, result cmdexec.Result, call sequence.Invocation) (*cmdexec.Execution, *cmdkernel.Task, error) {
	k, err := cmdexec.StartKernel(result, cmdkernel.Start{})
	if err != nil {
		return nil, nil, err
	}
	resultContract := contract(availableUserSequence, feature.StateSequence, feature.ResultSequence, result.CommandID, feature.SequencePublication()).effectiveResult()
	k.EffectContract = &resultContract
	e := cmdexec.New(result, k, r)
	anchor, err := e.Kernel.BeginTask("sequence", cmdkernel.Guard{}, true)
	if err != nil {
		return nil, nil, err
	}
	e.Kernel.FinishBody(nil)

	a.prepareCommandInvocation(e, "command-sequence", r.owner)
	a.beginCommandRecord(e, "command-sequence", call.Label, r.owner, UICommandRequest{ID: result.CommandID, Source: call.Source, Arguments: call.Arguments}, call.Revision)
	a.captureExecutionReceipts(e)
	a.rememberCommandExecution(e)
	return e, anchor, nil
}
func (h sequenceBridge) Post(fn func()) {
	a := h.a
	if a.uiPost != nil {
		a.uiPost(fn)
	} else if a.win != nil {
		a.win.Update(fn)
	} else {
		fn()
	}
}

func (h sequenceBridge) Invoke(step sequence.Leaf) cmdexec.Result {
	return h.a.executeSequenceLeaf(h.r, step)
}
func (a *App) executeSequenceLeaf(r *commandSequenceRun, step sequence.Leaf) cmdexec.Result {
	if err := a.checkSequenceInverse(r, step.Index); err != nil {
		return cmdexec.Result{RequestID: operation.Token(), CommandID: step.Command, Status: "rejected", Error: &cmdkernel.Error{Code: "undo_changed", Message: a.tr(err.Error())}}
	}
	def, _ := findCommand(step.Command)
	var values map[string]json.RawMessage
	_ = json.Unmarshal(step.Arguments, &values)
	owner, p, err := a.sequenceLeafOwner(r, def, values)
	if err == nil && len(step.Sources) > 0 {
		err = a.checkStepSources(r, def, values, step.Sources, owner, p)
	}

	if err == nil {
		err = sequence.CheckGroup(r.groupOwner, owner, values, def.group.Resolved)
	}
	if err != nil {
		return cmdexec.Result{RequestID: operation.Token(), CommandID: step.Command, Status: "rejected", Error: &cmdkernel.Error{Code: "context_changed", Message: a.tr(err.Error())}}
	}
	r.exports = def.exports
	raw, _ := sequence.JSON(values)
	return a.dispatchSequenceStep(UICommandRequest{Version: UICommandSchema, ID: step.Command, Arguments: raw, Source: "composite", sequence: &sequenceInvocation{run: r, parent: step.Parent, root: step.Root, step: step.ID}}, owner, p)
}

func (a *App) stopSequence(r *commandSequenceRun, cause string, reason *cmdkernel.Error) {
	if r != nil {
		r.driver.Stop(sequenceBridge{a, r}, cause, reason)
	}
}
func (h sequenceBridge) Await(id string) (found, pending bool) {
	child := h.a.commands.Execution(id)
	if child == nil {
		return false, false
	}
	h.r.active = child
	if !child.Kernel.Running() {
		return true, false
	}
	prior := child.Kernel.OnTerminal
	child.Kernel.OnTerminal = func() {
		if prior != nil {
			prior()
		}
		h.r.driver.Schedule(h)
	}
	return true, true
}
func (h sequenceBridge) Result() (cmdexec.Result, sequence.Published, bool) {
	child := h.r.active
	if child.Kernel.Running() {
		return cmdexec.Result{}, sequence.Published{}, false
	}
	result := executionResult(child)
	h.r.active = nil
	values, address := h.r.exports.Outputs(result)
	origin := sequence.Origin{Owner: address}
	if address.PageID != "" {
		_, p := h.a.navigationEffectPage(address)
		origin.Instance = h.r.pages[p]
	}
	return result, sequence.Published{Outputs: values, Origin: origin}, true
}
func (h sequenceBridge) CancelChild(cause, message string) cmdexec.Result {
	child := h.r.active
	for _, ref := range h.a.commandJobRefs() {
		if ref.job.Command != nil && ref.job.Command.Execution == child {
			ref.job.Stop()
		}
	}
	child.Kernel.Cancel(cause, message)
	return executionResult(child)
}
func (h sequenceBridge) Committed(value cmdkernel.StateToken) {
	for _, b := range h.r.barriers {
		token := value
		b.execution.Result.CommittedToken = &token
		b.execution.Result.AfterToken = token
	}
}
func (h sequenceBridge) CloseFrame(result sequence.FrameResult) {
	n := len(h.r.barriers) - 1
	if n < 0 || h.r.barriers[n].execution.Result.RequestID != result.RequestID {
		return
	}
	b := h.r.barriers[n]
	if b.execution.Kernel.Running() {
		b.execution.Result.Data = result.Summary
		b.anchor.Close(result.TaskStatus)
		b.execution.Kernel.Pending = 0
		b.execution.Kernel.Terminate(result.Status, result.Reason)
	}
	h.r.barriers[n] = sequenceBarrier{}
	h.r.barriers = h.r.barriers[:n]
}
func (h sequenceBridge) Complete(info sequence.Completion) { h.a.finishSequenceRun(h.r, info) }
func (a *App) finishSequenceRun(r *commandSequenceRun, info sequence.Completion) {
	if info.Seal {
		a.sealSequenceUndo(r, info)
	}
	delete(a.sequences.live, info.RequestID)
	a.sequences.history = a.sequences.history.WithFinished(r.driver)
	r.inverse, r.sources, r.pages = nil, nil, nil
	r.barriers, r.active = nil, nil
	r.owner, r.page = nil, nil
	r.report = reportTarget{}
	r.groupOwner, r.groupEntries = nil, nil
}
