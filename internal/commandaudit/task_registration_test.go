package commandaudit

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

func TestTaskRegistrationRejectsMissingOrBorrowedOwners(t *testing.T) {
	for _, tc := range []struct{ file, body, reason string }{
		{"internal/cmdexec/slot.go", `func(execution *Execution)TaskRejection(parent *Task)string{return ""}`, "loses root or parent contract"},
		{"internal/cmdexec/slot.go", `func(j *Slot)RegisterTask(){j.Command=x}`, "missing required scheduling"},
		{"internal/cmdexec/other.go", `func(j *Slot)RegisterTask(){launch()}`, "outside slot owner"},
		{"internal/cmdexec/slot.go", `func(j *Slot)RegisterTask(){launch()}`, "unbounded owner helper"},
		{"internal/app/ui_command_execution.go", `func(a *App)trackUICommandTask(execution *cmdexec.Execution,parent *cmdexec.Task)bool{if !a.taskOwnerAllowed(execution,parent){return false};return true}`, "missing slot registration"},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), tc.file, "package owner\n"+tc.body, 0)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		taskOwnershipSource(&r, tc.file, file)
		if !strings.Contains(strings.Join(r.Violations, "\n"), tc.reason) {
			t.Error(tc.reason, r.Violations)
		}
	}
}
