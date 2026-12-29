package panels

import (
	"testing"
)

func TestWorkspaceWarningTakesPriorityWithoutObservingCommandFailure(t *testing.T) {
	var n State
	if n.ApplicationError("error") != "error" {
		t.Fatal("missing error")
	}
	n = n.WithWorkspaceError("warning")
	if n.ApplicationError("error") != "warning" || n.Count() != 0 {
		t.Fatal("priority or side effect")
	}
}
