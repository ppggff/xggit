package cmdexec

import (
	"testing"

	"xggit/internal/cmdkernel"
)

func TestPreparedIdentityChecksBothSides(t *testing.T) {
	const req, cmd = "request", "target"
	var absent *Execution
	if absent.IdentityMismatch(req, cmd) || (&Execution{}).IdentityMismatch(req, cmd) {
		t.Fatal("missing preparation must use the missing contract diagnostic")
	}
	e := New(Result{RequestID: req, CommandID: cmd}, &cmdkernel.Execution{Result: cmdkernel.Result{ExecutionID: req, CommandID: cmd}}, nil)
	if e.IdentityMismatch(req, cmd) {
		t.Fatal("identity depends on the payload")
	}
	for _, field := range []*string{&e.Result.RequestID, &e.Result.CommandID, &e.Kernel.Result.ExecutionID, &e.Kernel.Result.CommandID} {
		before := *field
		*field = "other"
		if !e.IdentityMismatch(req, cmd) {
			t.Error("foreign identity", e)
		}
		*field = before
	}
}
