package app

// Cross-feature coordination. Admit requests, run the registered route and coordinate task
// ownership, receipts, window handoff and completion.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/body"
	"xggit/internal/feature/panels"
	"xggit/internal/feature/sequence"
	"xggit/internal/operation"
)

func commandOrigin(state *UIStateSnapshot) cmdexec.Context {
	return cmdexec.Origin(state.ActiveRepository, state.ActivePage, state.Repositories, func(r *UIRepositoryState) (bool, string, string) { return r.Active, r.SourceID, r.Worktree })
}

// ExecuteUICommand runs on the application owner thread. With a dispatcher,
// async reads return accepted and settle on delivery. Without one, explicit
// file and history selections finish their reads on the calling thread.
func (a *App) ExecuteUICommand(req UICommandRequest) cmdexec.Result {
	result := a.executeUICommand(req)
	if call := req.sequence; call != nil {
		if a.commands.Execution(result.RequestID) == nil && result.Status == "completed" {
			// Standalone queries remain unrecorded; a query called by a sequence
			// still receives an independently inspectable execution identity.
			if d, ok := findCommand(result.CommandID); ok && commandBinding(d.handler).Query {
				kernel, err := cmdexec.StartKernel(result, cmdkernel.Start{})
				if err == nil {
					resultContract := d.contract.effectiveResult()
					kernel.EffectContract = &resultContract
					e := &cmdexec.Execution{Result: result, Kernel: kernel, Observation: true}
					a.rememberCommandExecution(e)
					kernel.FinishBody(nil)
				}
			}
		}
		a.operationStore().LinkCommand(result.ActionID, call.parent, call.root, call.step, 0)
	}
	return result
}
func (a *App) executeUICommand(req UICommandRequest) cmdexec.Result {
	d, known := findCommand(req.ID)
	before := a.observeUIState(d.form.previewState)
	result := cmdexec.Result{Version: UICommandSchema, RequestID: operation.Token(), CommandID: req.ID, Status: "rejected", BeforeToken: before.Token, AfterToken: before.Token, OriginContext: commandOrigin(&before)}
	if call := req.sequence; call != nil {
		// Original identity exists throughout preparation, effects and paired
		// persistence, including synchronous children. It is never filled late.
		result.ParentRequestID, result.RootRequestID, result.StepID = call.parent, call.root, call.step
	}
	reject := func(code, message string) cmdexec.Result {
		result.Status = "rejected"
		result.Error = &cmdkernel.Error{Code: code, Message: a.tr(message)}
		return result
	}
	if failure := result.CheckRequest(req.Version, req.Expected,
		func() bool { return known || a.commandBook.Entry(req.ID) != nil },
		func() bool { return a.restarts.Pending() && (!known || !commandBinding(d.handler).Query) },
	); failure != nil {
		return reject(failure.Code, failure.Message)
	}
	// A direct request first sees its subject at admission. A gesture or
	// an enclosing sequence may already own an earlier observation.
	if !known {
		if !req.capturedReport().bound {
			req = req.withReport(bindReport(before.Automation.ReportVersion))
		}
		return a.executeUserSequence(req, result)
	}
	args, refusal := a.admitCommandInput(d, req.Arguments)
	if refusal != nil {
		return reject(refusal.Code, refusal.Message)
	}
	// The public execution ID also identifies retries of the original
	// operation. Loading a form, restoring it or validating a plan cannot
	// create an executable write or a reusable key.
	if key := d.target.IntentKey; key != "" && !args.Present[key] && (req.sequence != nil || req.capture != nil && req.capture.userIntent) {
		args.IntentID = result.RequestID
	}
	if d.target.Subject != nil && d.target.Subject(args) == feature.UsageReport && !req.capturedReport().bound {
		req = req.withReport(bindReport(before.Automation.ReportVersion))
	}
	if req.sequence == nil && d.contract.result == feature.ResultUndo {
		if sequence.InverseBusy(a.sequences.live, a.current(), func(run *commandSequenceRun) (*session, bool) { return run.owner, run.inverse != nil }) {
			return reject("unavailable", "组合撤销或重做仍在执行")
		}
		if plan := a.sequenceUndoPlan(d.form.replay == sequence.Redo); plan != nil {
			return a.startSequencePlan(req, result, plan)
		}
	}
	route := d.formalRoute
	result.Status = "completed"
	if route.query != nil {
		value, failure := route.query(a, before, args, req.capture)
		if failure != nil {
			return reject(failure.Code, failure.Message)
		}
		result.Data = value
		return result
	}
	if route.prepare == nil {
		return reject("missing_handler", "命令缺少正式执行处理器")
	}
	if route.candidate && req.capture != nil && req.capture.candidate != nil {
		if err := a.validateNav(*req.capture.candidate); err != nil {
			return reject("invalid_target", err.Error())
		}
	}
	prepared, err := route.prepare(a, req, args)
	if err != nil {
		return reject(feature.RejectionCode(err), err.Error())
	}
	if !prepared.readyFor(req.ID) {
		return reject("missing_contract", "命令缺少正式执行合同")
	}
	invocation := prepared.invocation
	if invocation.action != "" {
		d.action = invocation.action
	}
	execution, err := prepared.start(result)
	if err != nil {
		return reject("execution_unavailable", err.Error())
	}
	if failure := cmdexec.AdmitAction(execution, result.RequestID, req.ID); failure != nil {
		return reject(failure.Code, failure.Message)
	}
	submission := panels.PlanSubmission(req.Source, d.windows == feature.ShowNavigator, invocation.dismissNavigator)
	resultContract := submission.Result(d.contract.effectiveResult())
	execution.Kernel.EffectContract = &resultContract
	if req.sequence != nil {
		execution.Attach(&sequenceParent{req.sequence.run})
	}
	execution.ApplicationControl = invocation.applicationControl
	a.rememberCommandExecution(execution)
	prior, priorTask := a.commands.active, a.commands.activeTask
	a.commands.active, a.commands.activeTask = execution, nil
	oldError := a.error
	owner := invocation.owner
	a.prepareCommandSteering(execution, d.action, owner)
	a.prepareCommandInvocation(execution, d.action, owner)
	if !execution.IsTransient() {
		a.beginCommandRecord(execution, d.action, req.ID, owner, req, 0)
	}
	// Actual effects and their consumers do not depend on history recording.
	execution.DismissSource = submission.DismissSource
	a.captureExecutionReceipts(execution)
	if a.win == nil && a.uiPost == nil && (cmdexec.ValueOf[body.Selection](execution) != nil || selectionOf(execution) != nil) {
		execution.LocalReadCompletions = []func(){}
	}
	applyErr := prepared.apply(a, execution)
	prepared = nil // Release the typed preparation capture; the original execution owns its intent.
	applied := cmdexec.AppliedAction(execution, applyErr)
	if applied && d.activityVisit && execution.Kernel.Pending == 0 {
		a.awaitActivityArrival(execution)
	}
	if submission.CloseAfterApply(applied, execution.Kernel.Pending) {
		a.coordinatePanelClose(execution, "navigator")
	}
	a.startPreviewResources()
	a.commands.active, a.commands.activeTask = prior, priorTask
	cmdexec.CompleteAction(execution, oldError, a.error, a.uiStateToken)
	// Only mutations reach this point. In particular, cancel has now cleared
	// the busy flag and either the old or the replacement list is authoritative.
	a.reconcileHistoryScan()
	return executionResult(execution)
}

// executionResult is the detached result of an execution. A sequence reports
// its current progress until it settles.
func executionResult(e *cmdexec.Execution) cmdexec.Result {
	v := e.Snapshot()
	if frozen, ok := v.Data.(UISequenceRun); ok {
		v.Data = sequence.Clone(frozen)
	} else if sequenceOf(e) != nil {
		v.Data = sequenceOf(e).driver.Snapshot()
	}
	return v
}

func (a *App) UICommandResult(requestID string) (cmdexec.Result, bool) {
	e := a.commands.Execution(requestID)
	if e == nil {
		return cmdexec.Result{}, false
	}
	result := executionResult(e)
	result.AfterToken = a.uiStateToken()
	return result, true
}

func (a *App) taskOwnerAllowed(execution *cmdexec.Execution, parent *cmdexec.Task) bool {
	ok, message := cmdexec.ValidateTask(execution, parent, builtinCommandExists, readsInBackground)
	if message != "" {
		a.reportError(message)
	}
	return ok
}

func (a *App) trackUICommandTask(execution *cmdexec.Execution, parent *cmdexec.Task, j *cmdexec.Slot, kind, run string, traceID, generation uint64) bool {
	if !a.taskOwnerAllowed(execution, parent) {
		return false
	}
	if execution == nil {
		return true
	}
	guard := a.typedTaskGuard(execution, j, generation)
	task, err := j.RegisterTask(execution, parent, guard, kind, run, traceID, generation)
	if err != nil {
		execution.Fail("task_registration_failed", err.Error())
		return false
	}
	a.observeCommandTask(execution, task.Kernel.State.ID, task.Kind, run, traceID)
	a.trackCatalogReloadTask(execution, j)
	return true
}

func (a *App) cancelUICommands() {
	a.logs.Release()
	for _, run := range a.sequences.live {
		a.stopSequence(run, "interrupted", &cmdkernel.Error{Code: "app_closed", Message: "application closed"})
	}
	for _, execution := range a.commands.All() {
		if a.restarts.Survives(execution.Result.RequestID) {
			continue
		}
		execution.Kernel.Cancel("app_closed", "application closed")
	}
}

func (a *App) commandContentFailure(err error) {
	cmdexec.ContentFailure(a.commands.active, a.commands.activeTask, err)
}

func (a *App) rememberCommandExecution(e *cmdexec.Execution) {
	a.commands.Remember(e)
}
