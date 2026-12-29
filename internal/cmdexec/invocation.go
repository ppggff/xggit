package cmdexec

import (
	"xggit/internal/cmdkernel"
)

// Origin captures the active source from a detached state observation.
// This describes where a command began, even when its target is elsewhere.
func Origin[R any](repository, page string, rows []R, source func(*R) (bool, string, string)) Context {
	v := Context{Repository: repository, PageID: page}
	for i := range rows {
		if active, id, path := source(&rows[i]); active {
			v.SourceID, v.Worktree = id, path
			break
		}
	}
	return v
}

// CheckRequest preserves refusal order. Only resolve a user command after
// checking the version. Do not inspect the state token until after restart.
func (r *Result) CheckRequest(version int, expected *cmdkernel.StateToken, known, blocked func() bool) *cmdkernel.Error {
	if version != r.Version {
		return &cmdkernel.Error{Code: "unsupported_schema", Message: "不支持的命令版本"}
	}
	if !known() {
		return &cmdkernel.Error{Code: "unknown_command", Message: "未知命令"}
	}
	if blocked() {
		return &cmdkernel.Error{Code: "unavailable", Message: "重启请求正在处理"}
	}
	if expected != nil && *expected != r.BeforeToken {
		return &cmdkernel.Error{Code: "stale_state", Message: "界面状态已变化，请重新查询"}
	}
	return nil
}

// StartPrepared consumes the target only after the original kernel accepts
// its identity. It transfers the preparation's release to that same kernel.
func StartPrepared(result Result, start cmdkernel.Start, release func(), target func() any) (*Execution, error) {
	k, err := StartKernel(result, start)
	if err != nil {
		return nil, err
	}
	k.OnTerminal = release
	return New(result, k, target()), nil
}

// CompleteAction runs only after the host has restored its previous active
// command. Locally delivered continuations can append more work to the queue.
func CompleteAction(execution *Execution, oldError, message string, token func() cmdkernel.StateToken) {
	if message != "" && message != oldError && execution.Kernel.Result.Error == nil {
		execution.Fail("execution_failed", message)
	}
	execution.Result.AfterToken = token()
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
		execution.Result.AfterToken = token()
	}
}

// ContentFailure preserves a blocked input and the first kernel failure,
// while still giving the current content task its terminal override.
func ContentFailure(e *Execution, task *Task, err error) {
	if err == nil || e == nil {
		return
	}
	if task != nil && task.Execution == e && task.Slot != nil && task.Slot.Seq == task.Generation && task.Slot.Result == "input_blocked" {
		return
	}
	if e.Kernel.Result.Error == nil {
		e.Fail("content_read_failed", err.Error())
	}
	if task != nil {
		task.Override = "content-error"
	}
}

// ValidateTask checks the concrete root and parent first, then the owning
// feature's read contract. Failed executions report through their kernel;
// the host reports only errors without one.
func ValidateTask(execution *Execution, parent *Task, registered func(string) bool, reads func(*Execution) bool) (bool, string) {
	message := execution.TaskRejection(parent)
	if message == "" && execution != nil && registered(execution.Result.CommandID) && !reads(execution) {
		message = "a feature's target does not say what its background work may still change"
	}
	if message == "" {
		return true, ""
	}
	if execution != nil && execution.Kernel != nil {
		execution.Fail("missing_task_contract", message)
		return false, ""
	}
	return false, message
}

// Reader is an intent whose command goes on reading after Apply. Before a
// result is installed, TaskGuard describes what it still belongs to.
type Reader interface {
	TaskGuard(generation uint64) cmdkernel.Guard
}

// Transient is an intent that can stay out of the operation history, which would
// keep what the user has typed.
type Transient interface {
	Transient() bool
}

func (e *Execution) HasReader() bool   { _, ok := IntentAs[Reader](e); return ok }
func (e *Execution) IsTransient() bool { v, ok := IntentAs[Transient](e); return ok && v.Transient() }

// AdmitAction distinguishes a foreign execution from an incomplete one.
// Only the local, malformed preparation may be canceled here. A query
// observation never acquires publication or task authority.
func AdmitAction(execution *Execution, requestID, commandID string) *cmdkernel.Error {
	if execution.IdentityMismatch(requestID, commandID) {
		return &cmdkernel.Error{Code: "missing_contract", Message: "正式准备返回了其它执行身份"}
	}
	if execution == nil || execution.Kernel == nil || execution.Observation || !execution.Typed() {
		if execution != nil && execution.Kernel != nil {
			execution.Kernel.Cancel("missing_contract", "missing formal command intent")
		}
		return &cmdkernel.Error{Code: "missing_contract", Message: "命令缺少正式执行合同"}
	}
	return nil
}

// AppliedAction preserves the first failure. An Apply error also prevents
// follow-up UI effects when cancellation has already closed the kernel.
func AppliedAction(execution *Execution, err error) bool {
	if err != nil {
		if execution.Kernel.Result.Error == nil {
			execution.Fail("execution_failed", err.Error())
		}
		return false
	}
	return execution.Kernel.Result.Error == nil
}
