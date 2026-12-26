package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/operations"
	"xggit/internal/operation"

	"github.com/egoist/mygo/ui"
)

func persistentReceiptStore(t *testing.T, a *App) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "operations")
	a.actions = operation.Open(dir)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		a.actions.Close(ctx)
	})
	return dir
}
func storedReceipts(t *testing.T, a *App, id string) operations.Receipts {
	t.Helper()
	r := a.ExecuteUICommand(a.pageCommandRequest("operations.receipts", string(cmdexec.EncodeArgs(cmdexec.Args{Target: id}))))
	if r.Status != "completed" {
		t.Fatal("query failed", r.Error)
	}
	return r.Data.(operations.Receipts)
}

func TestReceiptPersistenceDedicatedPanelQueryAndRestart(t *testing.T) {
	a, _, p := selectionFixture(t, 2, 40)
	dir := persistentReceiptStore(t, a)
	legacy := seedOperation(a, "layout", "old uninstrumented", "")
	r := auxiliaryRun(t, a, "message.open", cmdexec.Args{Target: p.timeline.ID(1)})
	dedicated := storedReceipts(t, a, r.ActionID)
	if !dedicated.Summary.Available || dedicated.Summary.Count != 1 || dedicated.History.Items[0].ExecutionID != r.RequestID || dedicated.History.Items[0].Effects[0].Kind != "message.opened" || dedicated.History.Executions[0].Route != "dedicated" {
		t.Fatal("dedicated fact not captured", dedicated)
	}
	if a.commands.executions[r.RequestID].Kernel.OnReceipt != nil {
		t.Fatal("terminal observer retained application")
	}
	panel := auxiliaryRun(t, a, "commands.open", cmdexec.Args{Target: "ui.state"})
	h := storedReceipts(t, a, panel.ActionID)
	if !h.Summary.Available || h.Summary.Count == 0 || h.History.Executions[0].Route != "dedicated" {
		t.Fatal("formal panel facts not captured", h)
	}
	if old := storedReceipts(t, a, legacy); old.Summary.Available || old.History != nil {
		t.Fatal("AfterApplied invented effects for old data")
	}
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "message"})
	empty := auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "message"})
	if v := storedReceipts(t, a, empty.ActionID); !v.Summary.Available || v.Summary.Count != 0 || v.History.Executions[0].Through != 0 {
		t.Fatal("no-change execution fabricated an effect", v)
	}
	revision, count := a.actions.Revision(), len(a.commands.order)
	got := storedReceipts(t, a, r.ActionID)
	got.History.Items[0].Effects[0].After[1] = '!'
	if a.actions.Revision() != revision || len(a.commands.order) != count || !json.Valid(storedReceipts(t, a, r.ActionID).History.Items[0].Effects[0].After) {
		t.Fatal("query wrote or aliased record data")
	}
	if missing := a.ExecuteUICommand(a.pageCommandRequest("operations.receipts", `{"target":"missing"}`)); missing.Status != "rejected" || len(a.commands.order) != count {
		t.Fatal("missing record query became an operation")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if !a.actions.Close(ctx) {
		t.Fatal("flush failed")
	}
	a.actions = operation.Open(dir)
	if a.actions.Status() != "" || !reflect.DeepEqual(dedicated, storedReceipts(t, a, r.ActionID)) || !reflect.DeepEqual(h, storedReceipts(t, a, panel.ActionID)) || a.actions.Revision() != 0 || len(a.commands.order) != count {
		t.Fatal("reopen replayed/changed committed receipts")
	}
}

func TestReceiptPersistenceAsyncCancelAndClearNeverCreateLateFacts(t *testing.T) {
	for _, clear := range []bool{false, true} {
		t.Run(map[bool]string{false: "cancel", true: "clear"}[clear], func(t *testing.T) {
			a, p, q := historyReadFixture(t)
			persistentReceiptStore(t, a)
			r := selectHistory(t, a, p, cmdexec.Args{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
			if r.Status != "accepted" {
				t.Fatal(r)
			}
			h := storedReceipts(t, a, r.ActionID)
			if h.Summary.Count != 1 || h.History.Items[0].Effects[0].Kind != "history.selection.applied" {
				t.Fatal("actual selection not persisted before async completion", h)
			}
			var late func()
			select {
			case late = <-q:
			case <-time.After(10 * time.Second):
				t.Fatal("no queued completion")
			}
			if clear {
				auxiliaryRun(t, a, "operations.clear", cmdexec.Args{})
			} else {
				auxiliaryRun(t, a, "page.cancel", cmdexec.Args{})
			}
			late()
			if clear {
				// Let all admitted reads commit after clear. Their runtime facts
				// still exist, but must not re-create descriptive history.
				current, _ := a.UICommandResult(r.RequestID)
				done := finishHistorySelection(t, a, q, current)
				if done.Status != "completed" || len(done.Receipts) < 2 {
					t.Fatal("clear canceled admitted reads", done)
				}
				if len(a.actions.Snapshot()) != 0 {
					t.Fatal("late fact/clear receipt resurrected history")
				}
			} else if got := storedReceipts(t, a, r.ActionID); !reflect.DeepEqual(h.History, got.History) {
				t.Fatal("canceled callback invented a body-ready effect", got)
			}
		})
	}
}

func TestReceiptPersistenceDisabledAndPanelRecoveryDoNotReplay(t *testing.T) {
	a, _, p := selectionFixture(t, 2, 40)
	persistentReceiptStore(t, a)
	a.actions.SetEnabled(false)
	r := auxiliaryRun(t, a, "message.open", cmdexec.Args{Target: p.timeline.ID(1)})
	if len(r.Receipts) != 1 || r.ActionID != "" || len(a.actions.Snapshot()) != 0 {
		t.Fatal("recording switch controlled application effects")
	}
	a.actions.SetEnabled(true)
	r = auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "message"})
	installOperationsViewFixture(a)
	setHistory(a, func(v *operations.SavedHistory) { v.ActionExpanded = r.ActionID })
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}}
	a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session()).WithForm("operations.receipts", a.commands.panel.Values())
	a.commands.panel.State = a.commands.panel.WithForm(a.commands.panel.ID(), map[string]string{"target": r.ActionID})
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var w workspaceState
	json.Unmarshal(data, &w)
	revision := a.actions.Revision()
	b := &App{prefs: a.prefs, actions: a.actions, resume: &workspaceRuntime{panels: &w.Panels}}
	b.restorePanels()
	if b.operations.State.Expanded() != r.ActionID || b.commands.panel.ID() != "operations.receipts" || b.commands.panel.Value("target") != r.ActionID || len(b.commands.order) != 0 || a.actions.Revision() != revision {
		t.Fatal("restoration executed query or replayed facts")
	}
	// The expanded-row entry prepares the same stable query form as the API.
	b.refreshTheme()
	b.commands.panel.State = b.commands.panel.WithVisibility(false, b.commands.panel.Session())
	tt := ui.NewTester(func(c *ui.Context) { b.beginWorkspaceFrame(); b.operationsView(c) }, 1100, 800)
	if err := tt.Click("实际收据 · 1"); err != nil {
		t.Fatal(err)
	}
	if b.commands.panel.ID() != "operations.receipts" || b.commands.panel.Value("target") != r.ActionID {
		t.Fatal("receipt UI bypassed command form")
	}
}
