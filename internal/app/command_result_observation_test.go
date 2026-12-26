package app

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/cmdexec"
)

func TestCommandPanelObservationPublishesActualTerminalOutsideProjection(t *testing.T) {
	for _, outcome := range []string{"completed", "failed", "canceled"} {
		t.Run(outcome, func(t *testing.T) {
			a, _, _ := readingFixture(t)
			q := fileSelectionQueue(a)
			auxiliaryRun(t, a, "commands.open", cmdexec.Args{Target: "history.search"})
			if outcome == "failed" {
				a.prefs.GitExecutable = filepath.Join(t.TempDir(), "missing-git")
			}
			r := a.ExecuteUICommand(a.pageExportRequest("history.search", cmdexec.Args{Query: cmdexec.Text("First"), Kind: "message"}))
			if r.Status != "accepted" {
				t.Fatal("read was not admitted", r.Status, r.Error)
			}
			a.setCommandPanelResult(r)
			if outcome == "canceled" {
				late := commandRecordCallback(t, q)
				auxiliaryRun(t, a, "page.cancel", cmdexec.Args{})
				late()
				r, _ = a.UICommandResult(r.RequestID)
			}
			done := waitReadLifecycle(t, a, q, r)
			if done.Status != outcome {
				t.Fatal("unexpected actual read outcome", done.Status, done.Error)
			}
			roots, output, poll := len(a.commands.order), a.commands.panel.JSON(), a.commands.panel.lastPoll
			for range 2 {
				projectedCommandFrame(a, false)
				_ = a.UIState()
			}
			if a.commands.panel.JSON() != output || a.commands.panel.lastPoll != poll || a.commands.panel.result.Status != "accepted" {
				t.Fatal("projection or state query published a terminal result")
			}
			a.maintainCommandPanelResult(time.Now())
			if a.commands.panel.result.Status != outcome || a.commands.panel.result.RequestID != done.RequestID || !strings.Contains(a.commands.panel.JSON(), `"status": "`+outcome+`"`) || len(a.commands.order) != roots {
				t.Fatal("Core observation lost terminal outcome or created a user root", a.commands.panel.result.Status)
			}
			actual, _ := a.UICommandResult(r.RequestID)
			if !reflect.DeepEqual(done.Receipts, actual.Receipts) || !reflect.DeepEqual(done.Tasks, actual.Tasks) {
				t.Fatal("display observation rewrote original execution facts")
			}
		})
	}
}

func TestCommandPanelObservationRejectsReplacedClosedAndRestoredTargets(t *testing.T) {
	for _, change := range []string{"run", "session", "request", "closed", "closing", "already-terminal", "wrong-result", "restored"} {
		t.Run(change, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			auxiliaryRun(t, a, "commands.open", cmdexec.Args{Target: "layout.panel"})
			done := auxiliaryRun(t, a, "layout.panel", cmdexec.Args{Panel: "sidebar", Visible: cmdexec.Bool(false)})
			pending := done
			pending.Status = "accepted"
			a.setCommandPanelResult(pending)
			v := commandPanelObservation{run: a.commandRun(), session: a.commands.panel.Session(), request: done.RequestID, result: done}
			switch change {
			case "run":
				v.run = "old-run"
			case "session":
				a.commands.panel.State = a.commands.panel.WithVisibility(a.commands.panel.Open(), a.commands.panel.Session()+1)
			case "request":
				a.setCommandPanelResult(cmdexec.Result{RequestID: "newer", Status: "accepted"})
			case "closed":
				a.commands.panel.State = a.commands.panel.WithVisibility(false, a.commands.panel.Session())
			case "closing":
				a.closing = true
			case "already-terminal":
				a.setCommandPanelResult(done)
			case "wrong-result":
				v.result.RequestID = "unrelated"
			case "restored":
				saved := a.snapshotCommandPanel()
				a.restoreCommandPanel(saved)
			}
			before := a.commands.panel.JSON()
			model, roots := a.commands.panel.output, len(a.commands.order)
			if a.publishCommandPanelObservation(v) || a.commands.panel.JSON() != before || a.commands.panel.output != model || len(a.commands.order) != roots {
				t.Fatal("late observer adopted another panel or execution")
			}
		})
	}
}
