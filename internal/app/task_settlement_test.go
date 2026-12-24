package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
)

// These isolate task publication and tracing, rather than pretending that a
// synthetic task has executed the native updater or its signed bundle checks.
func TestTaskCancellationPolicyPreservesActualSettlementAndTrace(t *testing.T) {
	for _, mode := range []string{"read", "installed", "rolled-back", "failed", "stale", "closing", "kernel-canceled"} {
		t.Run(mode, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			q := fileSelectionQueue(a)
			store, prior := diagnostic.New(), diagnostic.Default
			diagnostic.Default = store
			t.Cleanup(func() { diagnostic.Default = prior; store.Close(context.Background()) })
			e, err := a.newAuxiliaryExecution(UICommandResult{Version: 1, RequestID: newCommandRequestID(), CommandID: "updates.install"}, &auxiliaryIntent{})
			if err != nil {
				t.Fatal(err)
			}
			var j job
			t.Cleanup(func() { j.stop(); e.kernel.Cancel("test_cleanup", "test ended") })
			entered := make(chan struct{})
			artifact := filepath.Join(t.TempDir(), "owned-result")
			policy := cmdkernel.SettleCanceledTransaction
			if mode == "read" {
				policy = cmdkernel.DiscardCanceledRead
			}
			a.commands.active = e
			published := false
			a.runTask(a.commands.active, a.commands.activeTask, &j, "", "owned-transaction", taskResources{}, policy, func(ctx context.Context) (func(), error) {
				close(entered)
				<-ctx.Done()
				actual := "previous"
				if mode == "installed" {
					actual = "installed"
				}
				if err := os.WriteFile(artifact, []byte(actual), 0600); err != nil {
					return nil, err
				}
				var outcomeErr error
				if mode == "rolled-back" {
					outcomeErr = context.Canceled
				}
				if mode == "failed" {
					outcomeErr = errors.New("owned settlement failed")
				}
				return func() {
					bytes, err := os.ReadFile(artifact)
					if err != nil {
						e.fail("fixture_read_failed", err.Error())
						return
					}
					task := a.commands.activeTask
					if err := task.kernel.Commit(a.typedTaskGuard(e, &j, j.seq), []cmdkernel.Effect{{Kind: "fixture.transaction.settled", Before: cmdkernel.Target{Reference: "prepared"}, After: cmdkernel.Target{Reference: string(bytes)}}}, func() cmdkernel.StateToken { published = true; e.result.Data = string(bytes); return a.UIState().Token }); err != nil {
						e.fail("fixture_publish_failed", err.Error())
					}
					if mode == "failed" {
						e.fail("settlement_failed", outcomeErr.Error())
					}
				}, outcomeErr
			})
			a.commands.active = nil
			e.kernel.FinishBody(nil)
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("worker never started")
			}
			if j.binding != nil {
				t.Fatal("transaction borrowed a Git binding")
			}
			j.cancel()
			late := awaitDiagnosticOwner(t, q)
			switch mode {
			case "stale":
				j.stop()
			case "closing":
				a.closing = true
				e.kernel.Cancel("app_closing", "closing")
			case "kernel-canceled":
				e.kernel.Cancel("canceled", "explicit root cancellation")
			}
			late()
			got := executionResult(e)
			expected := "completed"
			if mode == "rolled-back" || mode == "read" || mode == "stale" || mode == "closing" || mode == "kernel-canceled" {
				expected = "canceled"
			}
			if mode == "failed" {
				expected = "failed"
			}
			shouldPublish := mode == "installed" || mode == "rolled-back" || mode == "failed"
			if got.Status != expected || published != shouldPublish || (len(got.Receipts) == 1) != shouldPublish {
				t.Fatal(mode, got.Status, got.Error, published, len(got.Receipts))
			}
			if mode == "installed" && got.Data != "installed" || mode == "rolled-back" && got.Data != "previous" {
				t.Fatal("result does not describe actual file", got.Data)
			}
			entries := store.Snapshot()
			expectedTrace := "ok"
			if mode == "read" || mode == "rolled-back" {
				expectedTrace = "canceled"
			}
			if mode == "failed" {
				expectedTrace = "error"
			}
			if len(entries) != 1 || entries[0].Result != expectedTrace {
				t.Fatal("work context relabeled settlement trace", mode, entries)
			}
		})
	}
}

func TestTaskMissingCancellationContractRejectsBeforeReplacingExistingJob(t *testing.T) {
	a, _, _ := operationFixture(t)
	e := testUICommandExecution(t, "updates.install")
	a.commands.active = e
	j := job{seq: 7, busy: true}
	called := false
	a.runTask(a.commands.active, a.commands.activeTask, &j, "", "invalid-contract", taskResources{}, 0, func(context.Context) (func(), error) { called = true; return nil, nil })
	a.commands.active = nil
	e.kernel.FinishBody(nil)
	got := executionResult(e)
	if called || j.seq != 7 || !j.busy || got.Status != "failed" || got.Error.Code != "missing_task_contract" {
		t.Fatal("missing contract started or superseded work", got, j.seq, j.busy, called)
	}
}
