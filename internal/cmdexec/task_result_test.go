package cmdexec

import (
	"context"
	"errors"
	"testing"
	"xggit/internal/cmdkernel"
)

func TestTaskReturnKeepsCancellationAndAppliedOutcomeSeparate(t *testing.T) {
	read, write := cmdkernel.DiscardCanceledRead, cmdkernel.SettleCanceledTransaction
	for _, tc := range []struct {
		policy                             cmdkernel.TaskCancellationPolicy
		canceled, fail, apply, bindFailure bool
	}{
		{read, false, false, true, false}, {read, true, false, false, false}, {read, true, true, false, false},
		{read, false, true, true, false}, {write, true, true, true, false}, {write, true, false, true, false}, {read, false, false, false, true},
	} {
		ctx, cancel := context.WithCancel(context.Background())
		if tc.canceled {
			cancel()
		}
		var workErr, bindErr error
		if tc.fail {
			workErr = errors.New("failed")
		}
		if tc.bindFailure {
			bindErr = errors.New("binding")
		}
		applied := false
		recorded := ""
		apply, err := RunRead(ctx, bindErr, tc.policy, func(context.Context) (func(), error) {
			if tc.bindFailure {
				t.Fatal("worker ran after binding error")
			}
			return func() { applied = true }, workErr
		}, func(result string, _ int) { recorded = result }, cancel)
		if recorded == "" || ctx.Err() == nil {
			t.Fatal(tc, recorded, ctx.Err())
		}
		want := workErr
		if tc.bindFailure {
			want = bindErr
		}
		if tc.canceled && tc.policy == read {
			want = context.Canceled
		}
		if err != want {
			t.Fatal(tc, err, want)
		}
		j := &Slot{Seq: 2}
		ApplyTaskResult(j, apply, err, tc.policy)
		if applied != tc.apply || tc.canceled && tc.policy == read && j.Err != "" {
			t.Fatal(tc, applied, j.Err)
		}
		j.Result = "input_blocked"
		if AppliedTaskResult(j, 2, err) != "input_blocked" || AppliedTaskResult(j, 1, err) != recorded {
			t.Fatal(tc, j.Result, recorded)
		}
	}
}
func TestWorkFailureLabelsOnlyTheAdmittedTask(t *testing.T) {
	for _, owned := range []bool{true, false} {
		e, err := StartPrepared(Result{RequestID: "1", CommandID: "test"}, cmdkernel.Start{}, nil, func() any { return new(int) })
		if err != nil {
			t.Fatal(err)
		}
		var slot Slot
		task := &Task{}
		if owned {
			task.Execution = e
		}
		FailWork(e, &slot, task, "code", "failed")
		if e.Result.Error.Code != "code" || slot.Result != "error" || slot.Err != "failed" || (task.Override == "error") != owned {
			t.Fatal(owned, e.Result.Error, task.Override)
		}
		e.Kernel.FinishBody(nil)
	}
}

func TestTaskPolicyRejectionRecognizesOnlyTheTwoContracts(t *testing.T) {
	for n := range 256 {
		policy := cmdkernel.TaskCancellationPolicy(n)
		message := TaskPolicyRejection(policy)
		if policy == cmdkernel.DiscardCanceledRead || policy == cmdkernel.SettleCanceledTransaction {
			if message != "" {
				t.Fatal(n, message)
			}
		} else if message != "missing task cancellation contract" {
			t.Fatal(n, message)
		}
	}
}
