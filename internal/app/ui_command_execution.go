package app

// Cross-feature coordination. Admit requests, run the registered route and coordinate task
// ownership, receipts, window handoff and completion.

import (
	"context"
	"errors"
	"xggit/internal/feature/sequence"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

func commandOrigin(state UIStateSnapshot) cmdexec.Context {
	value := cmdexec.Context{Repository: state.ActiveRepository, PageID: state.ActivePage}
	for _, repo := range state.Repositories {
		if repo.Active {
			value.SourceID, value.Worktree = repo.SourceID, repo.Worktree
			break
		}
	}
	return value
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
			if d, ok := findCommand(result.CommandID); ok && d.handler.query() {
				kernel, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID})
				if err == nil {
					resultContract := d.contract.info().Result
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
	result := cmdexec.Result{Version: UICommandSchema, RequestID: newCommandRequestID(), CommandID: req.ID, Status: "rejected", BeforeToken: before.Token, AfterToken: before.Token, OriginContext: commandOrigin(before)}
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
	if req.Version != UICommandSchema {
		return reject("unsupported_schema", "不支持的命令版本")
	}
	if !known && a.commandBook.Entry(req.ID) == nil {
		return reject("unknown_command", "未知命令")
	}
	if a.restarts.Pending() && (!known || !d.handler.query()) {
		return reject("unavailable", "重启请求正在处理")
	}
	if req.Expected != nil && *req.Expected != before.Token {
		return reject("stale_state", "界面状态已变化，请重新查询")
	}
	if !known {
		return a.executeUserSequence(req, result)
	}
	args, refusal := a.admitCommandInput(d, req.Arguments)
	if refusal != nil {
		return reject(refusal.Code, refusal.Message)
	}
	if req.sequence == nil && d.contract.result == feature.ResultUndo {
		for _, run := range a.sequences.live {
			if run.plan.replay != nil && run.owner == a.current() {
				return reject("unavailable", "组合撤销或重做仍在执行")
			}
		}
		if plan, root := a.sequenceUndoPlan(d.form.replay == sequence.Redo); plan != nil {
			return a.startSequencePlan(req, result, plan, root, nil)
		}
	}
	route := d.formalRoute
	result.Status = "completed"
	if route.query != nil {
		value, failure := route.query(a, before, args)
		if failure != nil {
			return reject(failure.Code, failure.Message)
		}
		result.Data = value
		return result
	}
	if route.prepare == nil {
		return reject("missing_handler", "命令缺少正式执行处理器")
	}
	if route.candidate && req.candidate != nil {
		if err := a.validateNav(*req.candidate); err != nil {
			return reject("invalid_target", err.Error())
		}
	}
	prepared, err := route.prepare(a, req, args)
	if err != nil {
		return reject(rejectionCode(err), err.Error())
	}
	if prepared == nil || prepared.start == nil || prepared.apply == nil {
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
	if execution.IdentityMismatch(result.RequestID, req.ID) {
		return reject("missing_contract", "正式准备返回了其它执行身份")
	}
	if execution == nil || execution.Kernel == nil || execution.Observation || !execution.Typed() {
		if execution != nil && execution.Kernel != nil {
			execution.Kernel.Cancel("missing_contract", "missing formal command intent")
		}
		return reject("missing_contract", "命令缺少正式执行合同")
	}
	resultContract := d.contract.info().Result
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
	if !transientCommand(execution) {
		a.beginCommandRecord(execution, d.action, req.ID, owner, req, 0)
	}
	// Actual effects and their consumers do not depend on history recording.
	execution.DismissSource = req.Source == "palette" && invocation.dismissNavigator
	a.captureExecutionReceipts(execution)
	if a.win == nil && a.uiPost == nil && (fileOf(execution) != nil || selectionOf(execution) != nil) {
		execution.LocalReadCompletions = []func(){}
	}
	applyErr := prepared.apply(a, execution)
	prepared = nil // Release the typed preparation capture; the original execution owns its intent.
	if err := applyErr; err != nil {
		if execution.Kernel.Result.Error == nil {
			execution.Fail("execution_failed", err.Error())
		}
	}
	if req.Source == "palette" && !d.form.opensNavigator && (!execution.DismissSource || execution.Kernel.Pending == 0) && applyErr == nil && execution.Kernel.Result.Error == nil {
		a.coordinatePanelClose(execution, "navigator")
	}
	a.startPreviewResources()
	a.commands.active, a.commands.activeTask = prior, priorTask
	if a.error != "" && a.error != oldError && execution.Kernel.Result.Error == nil {
		execution.Fail("execution_failed", a.error)
	}
	execution.Result.AfterToken = a.uiStateToken()
	execution.Kernel.FinishBody(nil)
	// The task owner and generation have now been captured by the initiating
	// port. Deliver through completeTask exactly as a window update would.
	if execution.LocalReadCompletions != nil {
		for len(execution.LocalReadCompletions) > 0 {
			deliver := execution.LocalReadCompletions[0]
			execution.LocalReadCompletions = execution.LocalReadCompletions[1:]
			deliver()
		}
		execution.LocalReadCompletions = nil
		execution.Result.AfterToken = a.uiStateToken()
	}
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
		v.Data = sequence.Clone(sequenceOf(e).view)
	}
	return v
}

// rejectionCode is the code a preparation gave for its refusal.
func rejectionCode(err error) string {
	if failure, ok := errors.AsType[*feature.Rejection](err); ok {
		return failure.Code
	}
	return "invalid_target"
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
	message := execution.TaskRejection(parent)
	if message == "" && execution != nil && builtinCommandExists(execution.Result.CommandID) && !readsInBackground(execution) {
		message = "a feature's target does not say what its background work may still change"
	}
	if message == "" {
		return true
	}
	if execution != nil && execution.Kernel != nil {
		execution.Fail("missing_task_contract", message)
	} else {
		a.reportError(message)
	}
	return false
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
	if err == nil || a.commands.active == nil {
		return
	}
	e := a.commands.active
	if task := a.commands.activeTask; task != nil && task.Execution == e && task.Slot != nil && task.Slot.Seq == task.Generation && task.Slot.Result == "input_blocked" {
		return
	}
	if e.Kernel.Result.Error == nil {
		e.Fail("content_read_failed", err.Error())
	}
	if task := a.commands.activeTask; task != nil {
		task.Override = "content-error"
	}
}

func (a *App) rememberCommandExecution(e *cmdexec.Execution) {
	a.commands.Remember(e)
}
