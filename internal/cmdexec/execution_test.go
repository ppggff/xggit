package cmdexec

import (
	"testing"
	"xggit/internal/cmdkernel"
)

func TestStartKernelUsesAdmittedCommandAndRequest(t *testing.T) {
	s := cmdkernel.Start{CommandID: "old", ExecutionID: "stale"}
	result := Result{RequestID: "admitted", CommandID: "history.latest"}
	e, err := StartKernel(result, s)
	if err != nil {
		t.Fatal(err)
	}
	defer e.CancelCtx()
	if e.Result.ExecutionID != result.RequestID || e.Result.CommandID != result.CommandID || s.CommandID != "old" || s.ExecutionID != "stale" {
		t.Fatal(e.Result, s)
	}
	if _, err = StartKernel(Result{}, s); err == nil {
		t.Fatal("stale identities accepted")
	}
	s.Guard.Owner.PageID = "page"
	if _, err = StartKernel(result, s); err == nil {
		t.Fatal("missing page incarnation bypassed")
	}
}
