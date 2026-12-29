package cmdexec

import (
	"context"
	"errors"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// TaskPolicyRejection validates the cancellation contract both before
// replacing a slot and when delivering the worker result.
func TaskPolicyRejection(policy cmdkernel.TaskCancellationPolicy) string {
	switch policy {
	case cmdkernel.DiscardCanceledRead, cmdkernel.SettleCanceledTransaction:
		return ""
	default:
		return "missing task cancellation contract"
	}
}

// RunRead runs the worker and closes its diagnostic span. Cancellation
// discards a read, but never relabels a transaction that already settled.
func RunRead(ctx context.Context, bindErr error, policy cmdkernel.TaskCancellationPolicy, work func(context.Context) (func(), error), finish func(string, int), cancel context.CancelFunc) (func(), error) {
	var apply func()
	err := bindErr
	if err == nil {
		apply, err = work(ctx)
	}
	traceErr := err
	if canceled := ctx.Err(); canceled != nil {
		// A settling transaction's returned outcome is authoritative. A
		// canceled work context cannot relabel an installed application.
		if policy == cmdkernel.DiscardCanceledRead {
			traceErr = canceled
			if err == nil {
				apply = nil // A worker that ignored cancellation is not a failure cleanup.
			}
			err = canceled
		}
	}
	result, code := gitread.ClassifyDiagnosticError(traceErr)
	finish(result, code)
	cancel()

	return apply, err
}

// UI apply may fail to persist a successfully probed configuration.
// A chained replacement of the same job must not relabel its parent task.
func AppliedTaskResult(j *Slot, id uint64, err error) string {
	if j.Seq == id && j.Result != "" && j.Result != "running" {
		return j.Result
	}
	result, _ := gitread.ClassifyDiagnosticError(err)
	return result
}

// Failure results may carry a UI cleanup, guarded by the same task generation
// as successes. Cancellation must never apply that cleanup to a newer view.
func ApplyTaskResult(j *Slot, apply func(), err error, policy cmdkernel.TaskCancellationPolicy) {
	if errors.Is(err, context.Canceled) && policy != cmdkernel.SettleCanceledTransaction {
		return
	}
	if err != nil {
		j.ReportError(err.Error())
	}
	if apply != nil {
		apply()
	}
}

// FailWork only overrides the active task of the same execution.
func FailWork(execution *Execution, slot *Slot, task *Task, code, message string) {
	if slot != nil {
		slot.SetOutcome("error", false, message)
		if task != nil && task.Execution == execution {
			task.Override = "error"
		}
	}
	execution.Fail(code, message)
}
