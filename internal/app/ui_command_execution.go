package app

import (
	"context"
	"fmt"
	"xggit/internal/cmdkernel"
)

func commandOrigin(state UIStateSnapshot) UICommandContext {
	value := UICommandContext{Repository: state.ActiveRepository, PageID: state.ActivePage}
	for _, repo := range state.Repositories {
		if repo.Active {
			value.SourceID, value.Worktree = repo.SourceID, repo.Worktree
			break
		}
	}
	return value
}

func (e *uiCommandExecution) fail(code, message string) {
	reason := &cmdkernel.Error{Code: code, Message: message}
	if e.kernel.MarkFailure(reason) {
		e.result.Error = cmdkernel.CloneError(reason)
	}
}

// ExecuteUICommand runs on the application owner thread. With a dispatcher,
// async reads return accepted and settle on delivery. Without one, explicit
// file and history selections finish their reads on the calling thread.
func (a *App) ExecuteUICommand(req UICommandRequest) UICommandResult {
	result := a.executeUICommand(req)
	if call := req.sequence; call != nil {
		if a.commands.executions[result.RequestID] == nil && result.Status == "completed" {
			// Standalone queries remain unrecorded; a query called by a sequence
			// still receives an independently inspectable execution identity.
			if d, ok := findCommand(result.CommandID); ok && commandDefinitionInfo(d).Kind == "query" {
				kernel, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID})
				if err == nil {
					resultContract := d.contract.info().Result
					kernel.EffectContract = &resultContract
					e := &uiCommandExecution{result: result, kernel: kernel, observation: true}
					a.rememberCommandExecution(e)
					kernel.FinishBody(nil)
				}
			}
		}
		a.operationStore().LinkCommand(result.ActionID, call.parent, call.root, call.step, 0)
	}
	return result
}
func (a *App) executeUICommand(req UICommandRequest) UICommandResult {
	before := a.observeUIState(req.ID == "ui.state")
	result := UICommandResult{Version: UICommandSchema, RequestID: newCommandRequestID(), CommandID: req.ID, Status: "rejected", BeforeToken: before.Token, AfterToken: before.Token, OriginContext: commandOrigin(before)}
	if call := req.sequence; call != nil {
		// Original identity exists throughout preparation, effects and paired
		// persistence, including synchronous children. It is never filled late.
		result.ParentRequestID, result.RootRequestID, result.StepID = call.parent, call.root, call.step
	}
	reject := func(code, message string) UICommandResult {
		result.Status = "rejected"
		result.Error = &cmdkernel.Error{Code: code, Message: a.tr(message)}
		return result
	}
	if req.Version != UICommandSchema {
		return reject("unsupported_schema", "不支持的命令版本")
	}
	d, ok := findCommand(req.ID)
	if !ok {
		if a.commands.definitions.entry(req.ID) != nil {
			if a.restartPending() {
				return reject("unavailable", "重启请求正在处理")
			}
			if req.Expected != nil && *req.Expected != before.Token {
				return reject("stale_state", "界面状态已变化，请重新查询")
			}
			return a.executeUserSequence(req, result)
		}
		return reject("unknown_command", "未知命令")
	}
	if a.restartPending() && commandDefinitionInfo(d).Kind != "query" {
		return reject("unavailable", "重启请求正在处理")
	}
	if req.Expected != nil && *req.Expected != before.Token {
		return reject("stale_state", "界面状态已变化，请重新查询")
	}
	args, err := parseCommandArguments(d, req.Arguments)
	if err != nil {
		return reject("invalid_arguments", err.Error())
	}
	args.automaticUpdate = req.automaticUpdate
	if commandNeedsPage(d, args) {
		if args.Page == "" {
			return reject("invalid_arguments", "请明确指定页面 ID")
		}
		if _, _, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil }); err != nil {
			return reject("invalid_target", err.Error())
		}
	}
	// Explicit owners are checked by the pure resolvers, independently
	// from a potentially unavailable foreground repository/page.
	if d.admission.foreground(args.Repository != "" || args.Page != "") {
		if reason := a.commandDisabled(d); reason != "" {
			return reject("unavailable", reason)
		}
	}
	if d.handler == handleUndo && args.ProjectionToken != "" {
		if s := a.current(); s == nil || args.ProjectionToken != a.undoState(s).Token {
			return reject("invalid_target", "逆向栈已变化，请重新查询")
		}
	}
	if req.sequence == nil && d.handler == handleUndo {
		for _, run := range a.commands.sequences.live {
			if run.plan.replay != nil && run.owner == a.current() {
				return reject("unavailable", "组合撤销或重做仍在执行")
			}
		}
		if plan, root := a.sequenceUndoPlan(req.ID == "history.redo"); plan != nil {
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
		if failure, ok := err.(*commandPreparationError); ok {
			return reject(failure.code, failure.message)
		}
		return reject("invalid_target", err.Error())
	}
	if prepared == nil || prepared.start == nil || prepared.apply == nil {
		return reject("missing_contract", "命令缺少正式执行合同")
	}
	invocation := prepared.invocation
	if invocation.action != "" {
		d.action = invocation.action
	}
	runtime := &a.commands
	if runtime.executions == nil {
		runtime.executions = map[string]*uiCommandExecution{}
	}
	execution, err := prepared.start(result)
	if err != nil {
		return reject("execution_unavailable", err.Error())
	}
	if execution != nil && execution.kernel != nil && (execution.result.RequestID != result.RequestID || execution.result.CommandID != req.ID || execution.kernel.Result.ExecutionID != result.RequestID || execution.kernel.Result.CommandID != req.ID) {
		return reject("missing_contract", "正式准备返回了其它执行身份")
	}
	if execution == nil || execution.kernel == nil || execution.observation || !execution.typed() {
		if execution != nil && execution.kernel != nil {
			execution.kernel.Cancel("missing_contract", "missing formal command intent")
		}
		return reject("missing_contract", "命令缺少正式执行合同")
	}
	resultContract := d.contract.info().Result
	execution.kernel.EffectContract = &resultContract
	if req.sequence != nil {
		execution.attach(&sequenceParent{req.sequence.run})
	}
	execution.applicationControl = invocation.applicationControl || featureDismissCommand(req.ID, args)
	a.rememberCommandExecution(execution)
	prior, priorTask := runtime.active, runtime.activeTask
	runtime.active, runtime.activeTask = execution, nil
	oldError := a.error
	owner := invocation.owner
	a.prepareCommandSteering(execution, d.action, owner)
	a.prepareCommandInvocation(execution, d.action, owner)
	a.beginCommandRecord(execution, d.action, req.ID, owner, req, 0)
	// Actual effects and their consumers do not depend on history recording.
	execution.dismissSource = req.Source == "palette" && invocation.dismissNavigator
	a.captureExecutionReceipts(execution)
	if a.win == nil && a.uiPost == nil && (fileOf(execution) != nil || selectionOf(execution) != nil) {
		execution.localReadCompletions = []func(){}
	}
	applyErr := prepared.apply(a, execution)
	prepared = nil // Release the typed preparation capture; the original execution owns its intent.
	if err := applyErr; err != nil {
		if execution.kernel.Result.Error == nil {
			execution.fail("execution_failed", err.Error())
		}
	}
	if req.Source == "palette" && req.ID != "navigation.open" && (!execution.dismissSource || execution.kernel.Pending == 0) && applyErr == nil && execution.kernel.Result.Error == nil {
		a.coordinatePanelClose(execution, "navigator")
	}
	a.startPreviewResources()
	runtime.active, runtime.activeTask = prior, priorTask
	if a.error != "" && a.error != oldError && execution.kernel.Result.Error == nil {
		execution.fail("execution_failed", a.error)
	}
	execution.result.AfterToken = a.uiStateToken()
	execution.kernel.FinishBody(nil)
	// The task owner and generation have now been captured by the initiating
	// port. Deliver through completeTask exactly as a window update would.
	if execution.localReadCompletions != nil {
		for len(execution.localReadCompletions) > 0 {
			deliver := execution.localReadCompletions[0]
			execution.localReadCompletions = execution.localReadCompletions[1:]
			deliver()
		}
		execution.localReadCompletions = nil
		execution.result.AfterToken = a.uiStateToken()
	}
	// Only mutations reach this point. In particular, cancel has now cleared
	// the busy flag and either the old or the replacement list is authoritative.
	a.reconcileHistoryScan()
	return executionResult(execution)
}

// executionResult is the detached result of an execution. A sequence reports
// its current progress until it settles.
func executionResult(e *uiCommandExecution) UICommandResult {
	v := e.snapshot()
	if frozen, ok := v.Data.(UISequenceRun); ok {
		v.Data = cloneSequenceRun(frozen)
	} else if sequenceOf(e) != nil {
		v.Data = cloneSequenceRun(sequenceOf(e).view)
	}
	return v
}

// snapshot copies the result. Data is shared, since only its command knows it.
func (e *uiCommandExecution) snapshot() UICommandResult {
	v := e.result
	v.Tasks = append([]UICommandTaskState(nil), v.Tasks...)
	if v.Error != nil {
		copy := *v.Error
		v.Error = &copy
	}
	if v.CommittedToken != nil {
		copy := *v.CommittedToken
		v.CommittedToken = &copy
	}
	kernel := e.kernel.Snapshot()
	if !e.observation {
		target := kernel.Target
		v.Target = &target
	}
	// A sequence may carry the latest actual child publication. Model changes
	// without a receipt never provide a committed token.
	for _, receipt := range kernel.Receipts {
		token := receipt.CommittedToken
		if v.CommittedToken == nil || token.Run == v.CommittedToken.Run && token.Revision >= v.CommittedToken.Revision {
			v.CommittedToken = &token
		}
	}
	v.Receipts = kernel.Receipts
	v.Status, v.Error = kernel.Status, kernel.Error
	for i := range v.Tasks {
		if binding := v.Tasks[i].Binding; binding != nil {
			copy := *binding
			v.Tasks[i].Binding = &copy
		}
		// Whole-execution shutdown can close a task before its worker callback.
		if v.Tasks[i].Status == "running" && i < len(kernel.Tasks) {
			v.Tasks[i].Status = kernel.Tasks[i].Status
		}
	}
	return v
}
func (a *App) UICommandResult(requestID string) (UICommandResult, bool) {
	e := a.commands.executions[requestID]
	if e == nil {
		return UICommandResult{}, false
	}
	result := executionResult(e)
	result.AfterToken = a.uiStateToken()
	return result, true
}
func (t *uiCommandTask) finish(result string) {
	if t == nil {
		return
	}
	defer func() { t.slot = nil }()
	if t.done || t.kernel.Done || !t.execution.kernel.Running() {
		return
	}
	t.done = true
	if t.override != "" {
		result = t.override
	}
	e := t.execution
	if t.index >= 0 {
		e.result.Tasks[t.index].Status = result
	}
	var reason *cmdkernel.Error
	if result != "ok" && result != "canceled" {
		reason = &cmdkernel.Error{Code: "task_failed", Message: fmt.Sprintf("%s: %s", t.kind, result)}
	}
	t.kernel.FinishResult(result, reason)
	e.result.Error = cmdkernel.CloneError(e.kernel.Result.Error)
}

func (a *App) taskOwnerAllowed(execution *uiCommandExecution, parent *uiCommandTask) bool {
	message := ""
	if execution != nil && (execution.kernel == nil || execution.observation || !execution.typed()) {
		message = "query or unprepared execution cannot own business tasks"
	} else if execution != nil && (!execution.kernel.Running() || execution.kernel.Applying || execution.kernel.Sealed && parent == nil) {
		message = "execution is closed for task registration"
	} else if parent != nil && (execution == nil || parent.execution != execution || parent.kernel == nil || parent.kernel.Owner != execution.kernel || parent.done || parent.kernel.Done) {
		message = "task parent does not belong to the original execution"
	}
	if message == "" {
		return true
	}
	if execution != nil && execution.kernel != nil {
		execution.fail("missing_task_contract", message)
	} else {
		a.error = message
	}
	return false
}

func (a *App) trackUICommandTask(execution *uiCommandExecution, parent *uiCommandTask, j *job, kind, run string, traceID, generation uint64) bool {
	if !a.taskOwnerAllowed(execution, parent) {
		return false
	}
	if execution == nil {
		return true
	}
	guard := a.typedTaskGuard(execution, j, generation)
	var task *cmdkernel.Task
	var err error
	if parent != nil {
		task, err = parent.kernel.ContinueTask(kindOrBackground(kind), guard, true)
	} else {
		task, err = execution.kernel.BeginTask(kindOrBackground(kind), guard, true)
	}
	if err != nil {
		execution.fail("task_registration_failed", err.Error())
		return false
	}
	index := len(execution.result.Tasks)
	if index >= 128 {
		index = -1
		execution.result.OmittedTasks++
	}
	if kind == "" {
		kind = "background"
	}
	if index >= 0 {
		state := UICommandTaskState{ExecutionID: execution.result.RequestID, ExecutionTaskID: task.State.ID, SourceID: j.sourceID, Location: j.location, Run: run, ID: traceID, Kind: kind, Generation: generation, Status: "running"}
		if j.binding != nil {
			info := j.binding.Info()
			state.Binding = &info
		}
		execution.result.Tasks = append(execution.result.Tasks, state)
	}
	j.command = &uiCommandTask{execution: execution, kernel: task, index: index, kind: kind, slot: j, generation: generation}
	a.observeCommandTask(execution, task.State.ID, kind, run, traceID)
	a.trackCatalogReloadTask(execution, j)
	return true
}

func kindOrBackground(kind string) string {
	if kind == "" {
		return "background"
	}
	return kind
}

func (a *App) cancelUICommands() {
	a.releaseDiagnosticLifetime()
	for _, run := range a.commands.sequences.live {
		a.stopSequence(run, "interrupted", &cmdkernel.Error{Code: "app_closed", Message: "application closed"})
	}
	for _, execution := range a.commands.executions {
		if a.restartSurvivesShutdown(execution) {
			continue
		}
		execution.kernel.Cancel("app_closed", "application closed")
	}
}

func (a *App) commandContentFailure(err error) {
	if err == nil || a.commands.active == nil {
		return
	}
	e := a.commands.active
	if task := a.commands.activeTask; task != nil && task.execution == e && task.slot != nil && task.slot.seq == task.generation && task.slot.result == "input_blocked" {
		return
	}
	if e.kernel.Result.Error == nil {
		e.fail("content_read_failed", err.Error())
	}
	if task := a.commands.activeTask; task != nil {
		task.override = "content-error"
	}
}
