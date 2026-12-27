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
			auxiliaryRun(t, a, "commands.open", formExample{Target: "history.search"})
			if outcome == "failed" {
				a.prefs.GitExecutable = filepath.Join(t.TempDir(), "missing-git")
			}
			r := a.ExecuteUICommand(a.pageExportRequest("history.search", historyMenuInput{Query: cmdexec.Text("First"), Kind: "message"}))
			if r.Status != "accepted" {
				t.Fatal("read was not admitted", r.Status, r.Error)
			}
			a.setCommandPanelResult(r)
			if outcome == "canceled" {
				late := commandRecordCallback(t, q)
				auxiliaryRun(t, a, "page.cancel", cmdexec.Empty{})
				late()
				r, _ = a.UICommandResult(r.RequestID)
			}
			done := waitReadLifecycle(t, a, q, r)
			if done.Status != outcome {
				t.Fatal("unexpected actual read outcome", done.Status, done.Error)
			}
			roots, output, poll := a.commands.Len(), a.commandPanel.JSON(), a.commandPanel.lastPoll
			for range 2 {
				projectedCommandFrame(a, false)
				_ = a.UIState()
			}
			if a.commandPanel.JSON() != output || a.commandPanel.lastPoll != poll || a.commandPanel.result.Status != "accepted" {
				t.Fatal("projection or state query published a terminal result")
			}
			a.maintainCommandPanelResult(time.Now())
			if a.commandPanel.result.Status != outcome || a.commandPanel.result.RequestID != done.RequestID || !strings.Contains(a.commandPanel.JSON(), `"status": "`+outcome+`"`) || a.commands.Len() != roots {
				t.Fatal("Core observation lost terminal outcome or created a user root", a.commandPanel.result.Status)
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
			auxiliaryRun(t, a, "commands.open", formExample{Target: "layout.panel"})
			done := auxiliaryRun(t, a, "layout.panel", panelExample{Panel: "sidebar", Visible: cmdexec.Bool(false)})
			pending := done
			pending.Status = "accepted"
			a.setCommandPanelResult(pending)
			v := commandPanelObservation{run: a.commandRun(), session: a.commandPanel.Session(), request: done.RequestID, result: done}
			switch change {
			case "run":
				v.run = "old-run"
			case "session":
				a.commandPanel.State = a.commandPanel.WithVisibility(a.commandPanel.Open(), a.commandPanel.Session()+1)
			case "request":
				a.setCommandPanelResult(cmdexec.Result{RequestID: "newer", Status: "accepted"})
			case "closed":
				a.commandPanel.State = a.commandPanel.WithVisibility(false, a.commandPanel.Session())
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
			before := a.commandPanel.JSON()
			model, roots := a.commandPanel.output, a.commands.Len()
			if a.publishCommandPanelObservation(v) || a.commandPanel.JSON() != before || a.commandPanel.output != model || a.commands.Len() != roots {
				t.Fatal("late observer adopted another panel or execution")
			}
		})
	}
}
