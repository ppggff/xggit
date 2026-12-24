package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/operation"
	"xggit/internal/operationsui"
	"xggit/internal/operationsview"
)

func operationsRecordFixture(t *testing.T) (*App, operation.Record, *ui.Tester) {
	t.Helper()
	a, s, _ := operationFixture(t)
	ensureUndoStorage(t, a)
	toggleFavoriteForTest(t, a, s, Bookmark{Kind: "branch", Target: "refs/heads/main", Label: "main"})
	var record operation.Record
	for _, r := range a.actions.Snapshot() {
		if r.Command != nil && r.Command.ID == "favorite.set" {
			record = r
			break
		}
	}
	if record.ID == "" {
		t.Fatal("fixture has no actual favorite record")
	}
	installOperationsViewFixture(a)
	return a, record, ui.NewTester(a.operationsView, 1100, 800)
}
func TestOperationsUICopyInspectAndReceiptsRetainActualRoots(t *testing.T) {
	a, record, tt := operationsRecordFixture(t)
	if err := tt.Click(actionLabel(record.Kind, "") + " · " + actionStatus(record.Status, "")); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("复制操作记录"); err != nil {
		t.Fatal(err)
	}
	var copied operation.Record
	if err := json.Unmarshal([]byte(tt.Clipboard()), &copied); err != nil || copied.ID != record.ID || copied.Command == nil || copied.Command.ID != "favorite.set" || !copied.Receipts.Summary().Available {
		t.Fatal("copy not actual record", err)
	}
	before := cmdkernel.Key(a.prefs.Stars)
	roots := len(a.commands.order)
	if err := tt.Click("查看命令与状态"); err != nil {
		t.Fatal(err)
	}
	result, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if len(a.commands.order) != roots+1 || result.CommandID != "commands.open" || result.Status != "completed" || a.actionView.open || a.commands.panel.id != "favorite.set" || cmdkernel.Key(a.prefs.Stars) != before || len(presentationFacts(result, "favorite.applied")) != 0 || len(presentationFacts(result, "panel.closed")) != 1 {
		t.Fatal("record inspect replayed or detached close", result.Status, result.Error, a.error, result.CommandID, a.actionView.open, a.commands.panel.open, a.commands.panel.id, len(a.commands.order)-roots)
	}
	if tt.HasText("操作历史") {
		t.Fatal("committed source close left its old projection onscreen")
	}
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "commands"})
	openTestPanel(t, a, "operations.open", cmdexec.Args{})
	auxiliaryRun(t, a, "operations.select", cmdexec.Args{Target: record.ID, Visible: cmdexec.Bool(true)})
	tt.Frame()
	if err := tt.Click(fmt.Sprintf("实际收据 · %d", record.Receipts.Summary().Count)); err != nil {
		t.Fatal(err)
	}
	if !a.actionView.open || a.commands.panel.id != "operations.receipts" || a.commands.panel.values["target"] != record.ID {
		t.Fatal("receipt inspector changed source semantics", a.error)
	}
}
func TestOperationsUIHeaderKeyboardKeepsItsOwnFocus(t *testing.T) {
	a, record, tt := operationsRecordFixture(t)
	label := actionLabel(record.Kind, "") + " · " + actionStatus(record.Status, "")
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if a.actionView.expanded != record.ID || !tt.Focused(label) {
		t.Fatal("expanded header lost focus", a.actionView.expanded, a.error)
	}
	tt.Key(0, ui.KeyEnter)
	if a.actionView.expanded != "" {
		t.Fatal("focused Enter could not collapse original row", a.error)
	}
	if err := tt.Click("搜索操作历史"); err != nil {
		t.Fatal(err)
	}
	tt.Type("main")
	if !tt.Focused("搜索操作历史") {
		t.Fatal("old row focus stole native text focus")
	}
}

func TestOperationsUIStoreCacheAndReadingCannotCrossReplacement(t *testing.T) {
	a, _, tt := operationsRecordFixture(t)
	old := a.actions
	oldRevision := old.Revision()
	replacement := operation.New()
	// Deliberately arrange equal revisions, the old cache fast path.
	for replacement.Revision() < oldRevision {
		replacement.Clear()
	}
	if replacement.Revision() != oldRevision {
		t.Fatal("fixture failed to match revisions")
	}
	a.actions = replacement
	tt.Frame()
	if len(a.operationsUIState().Candidates) != 0 || a.actionView.entriesStore != replacement {
		t.Fatal("old Store cache entered replacement projection")
	}
}

func TestOperationsUIPendingUndoCannotRetargetNewOwner(t *testing.T) {
	for _, mode := range []string{"epoch", "session"} {
		t.Run(mode, func(t *testing.T) {
			a, _, tt := operationsRecordFixture(t)
			s := a.current()
			label := "撤销 · 添加收藏 · main"
			bounds, ok := tt.Find(label)
			if !ok {
				t.Fatal("missing real inverse button")
			}
			tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			if mode == "epoch" {
				s.commandEpoch++
			} else {
				copy := *s
				a.sessions.Replace(a.sessions.Index(), &copy)
			}
			roots, stars := len(a.commands.order), cmdkernel.Key(a.prefs.Stars)
			tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			tt.Frame()
			if len(a.commands.order) != roots || cmdkernel.Key(a.prefs.Stars) != stars || len(s.undo.past) != 1 {
				t.Fatal("pending inverse adopted new owner", a.error)
			}
			if err := tt.Click(label); err != nil || len(a.current().undo.past) != 0 {
				t.Fatal("fresh inverse could not use new owner", err, a.error)
			}
		})
	}
}
func TestOperationsUIOldStoreAndCloseReopenCannotAdoptPendingRow(t *testing.T) {
	for _, mode := range []string{"store", "panel"} {
		t.Run(mode, func(t *testing.T) {
			a, record, tt := operationsRecordFixture(t)
			label := actionLabel(record.Kind, "") + " · " + actionStatus(record.Status, "")
			bounds, ok := tt.Find(label)
			if !ok {
				t.Fatal("row missing")
			}
			var frame operationsFrame
			_ = ui.NewTester(func(c *ui.Context) { frame = a.operationsProjection(c) }, 1100, 800)
			tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			if mode == "store" {
				dir := t.TempDir()
				raw, err := json.Marshal(struct {
					Version int
					Records []operation.Record
				}{2, a.actions.Snapshot()})
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(filepath.Join(dir, "history.json"), raw, 0600); err != nil {
					t.Fatal(err)
				}
				a.actions = operation.Open(dir)
				t.Cleanup(func() { a.actions.Close(context.Background()) })
			} else {
				auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "operations"})
				openTestPanel(t, a, "operations.open", cmdexec.Args{})
			}
			roots := len(a.commands.order)
			tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			tt.Frame()
			if len(a.commands.order) != roots || a.actionView.expanded != "" {
				t.Fatal("pending row adopted replacement", a.error)
			}
			v := frame.model.Values()
			if err := a.consumeOperationsReport(frame, operationsui.Report{Reading: v.Reading, Actions: []operationsui.Action{{Kind: operationsview.Select, Source: "button", Scene: v.Scene, Token: v.Token, Target: record.ID, Enabled: true}}}); err == nil {
				t.Fatal("old report crossed replacement")
			}
		})
	}
}
func TestOperationsUICombinedUndoRedoConsumesStoredPayloads(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	id := saveSequence(t, a, `{"name":"UI favorites","undo":"group","steps":[`+favoriteSteps(p.commit.OID)+`]}`)
	r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	if r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	before := saveUndo(s.undo.past)
	installOperationsViewFixture(a)
	tt := ui.NewTester(a.operationsView, 1100, 800)
	if err := tt.Click("撤销 · UI favorites · 2/2"); err != nil {
		t.Fatal(err)
	}
	if len(s.undo.past) != 0 || len(s.undo.future) != 2 {
		t.Fatal("UI did not undo actual group", a.error)
	}
	if err := tt.Click("重做 · UI favorites · 2/2"); err != nil {
		t.Fatal(err)
	}
	if len(s.undo.past) != 2 || len(s.undo.future) != 0 || len(a.prefs.Stars[s.repo.Identity()]) != 0 {
		t.Fatal("UI did not redo actual group", a.error)
	}
	for i, entry := range s.undo.past {
		if undoPayloadKey(entry) != undoPayloadKey(loadUndo(before)[i]) || entry.group == nil || entry.group.Root != r.RequestID {
			t.Fatal("UI inferred inverse instead of retaining original payload")
		}
	}
}
func TestOperationsUIFailedInspectionKeepsSourceAndMalformedTargetsFail(t *testing.T) {
	a, _, _ := operationFixture(t)
	id := seedOperation(a, "unknown", "old command", "/repo")
	a.actions.Command(id, "missing.command", "button", "old", json.RawMessage(`{}`), 0)
	installOperationsViewFixture(a)
	auxiliaryRun(t, a, "operations.select", cmdexec.Args{Target: id, Visible: cmdexec.Bool(true)})
	tt := ui.NewTester(a.operationsView, 1100, 800)
	if err := tt.Click("查看命令与状态"); err != nil {
		t.Fatal(err)
	}
	r, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if !strings.Contains(a.error, "原命令定义已不可用") || !a.actionView.open || a.commands.panel.open || r.CommandID == "commands.open" {
		t.Fatal("failed original command closed source", r.Status, r.Error, r.CommandID, a.actionView.open, a.commands.panel.open, a.commands.panel.id, a.error)
	}
	for _, args := range []string{`{"operation":"missing"}`, `{"operation":"` + id + `","target":"ui.state"}`, `{"operation":"` + id + `","fields":[{"name":"target","value":"x"}]}`} {
		r := a.ExecuteUICommand(a.pageCommandRequest("commands.open", args))
		if r.Status != "rejected" || !a.actionView.open || a.commands.panel.open {
			t.Fatal("malformed inspection redirected original intent", r.Status, r.Error)
		}
	}
}
func TestOperationsUIHistorySaveFailureRemainsVisibleAndMemoryRetained(t *testing.T) {
	a, _, _ := operationFixture(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "history.json"), 0700); err != nil {
		t.Fatal(err)
	}
	a.actions = operation.Open(dir)
	t.Cleanup(func() { a.actions.Close(context.Background()) })
	id := seedOperation(a, "favorite", "memory retained", "/repo")
	installOperationsViewFixture(a)
	tt := ui.NewTester(a.operationsView, 1100, 800)
	deadline := time.Now().Add(5 * time.Second)
	for a.actions.Status() == "" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	tt.Frame()
	if a.UIState().Operations.Failure == "" || !tt.HasText("操作历史暂无法保存，当前记录仅保留在内存") {
		t.Fatal("history failure invisible")
	}
	if _, ok := a.retainedOperation(id); !ok {
		t.Fatal("save failure discarded memory record")
	}
	if err := tt.Click(actionLabel("favorite", "") + " · " + actionStatus("succeeded", "")); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("复制操作记录"); err != nil || !strings.Contains(tt.Clipboard(), "memory retained") {
		t.Fatal("memory-only record unusable", err, a.error)
	}
}

func TestOperationsUITaskDiagnosticsUsesOriginalRunAndSameRootClose(t *testing.T) {
	a, record, tt := operationsRecordFixture(t)
	_, wait := gitSettingQueue(t, a)
	a.actions.Task(record.ID, "load-history", "older-run", 7)
	auxiliaryRun(t, a, "operations.select", cmdexec.Args{Target: record.ID, Visible: cmdexec.Bool(true)})
	tt.Frame()
	label := fmt.Sprintf("#7 %s · %s", actionTaskLabel("load-history", ""), actionTaskResult("running", ""))
	roots := len(a.commands.order)
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != roots+1 {
		t.Fatal("task diagnostics created detached roots")
	}
	execution := a.commands.executions[a.commands.order[len(a.commands.order)-1]]
	intent := auxiliaryOf(execution).logRead
	r := wait(execution.Result.RequestID)
	if intent.operationStore != nil || auxiliaryOf(execution).logRead != nil {
		t.Fatal("terminal diagnostics retained source capability")
	}
	if r.Status != "completed" || a.actionView.open || !a.diagnostic.fromOperations || a.diagnostic.actionID != record.ID || a.diagnostic.taskRun != "older-run" || a.diagnostic.taskID != 7 || len(presentationFacts(r, "operations.diagnostics.opened")) != 1 {
		t.Fatal("task link changed original run or close ownership", r.Status, r.Error, a.error)
	}
}

func TestOperationDiagnosticsPreparationCannotAdoptNewSource(t *testing.T) {
	for _, mode := range []string{"store", "panel", "filter"} {
		t.Run(mode, func(t *testing.T) {
			a, record, _ := operationsRecordFixture(t)
			fileSelectionQueue(a)
			intent, err := a.resolveOperationControl("operations.diagnostics", cmdexec.Args{Target: record.ID})
			if err != nil || !a.diagnosticReadValid(intent.logRead) {
				t.Fatal("invalid original diagnostics preparation", err)
			}
			switch mode {
			case "store":
				a.actions = operation.New()
			case "panel":
				a.actionView.session++
			case "filter":
				a.actionView.filter = "replacement"
			}
			if a.diagnosticReadValid(intent.logRead) {
				t.Fatal("prepared read adopted replacement source")
			}
		})
	}
}
func TestOperationsUIReadingAndFilterRestoreWithoutReplay(t *testing.T) {
	a, _, _ := operationFixture(t)
	for i := 0; i < 100; i++ {
		seedOperation(a, "favorite", fmt.Sprint("saved-", i), "/repo")
	}
	installOperationsViewFixture(a)
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}}
	tt := ui.NewTester(a.operationsView, 1100, 800)
	if err := tt.Click("搜索操作历史"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("saved-")
	list, ok := tt.Find("用户操作列表")
	if !ok {
		t.Fatal("no list")
	}
	tt.Scroll(list.X+list.W/2, list.Y+list.H/2, 0, 240)
	tt.Frame()
	tt.Frame()
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: a.prefs, actions: a.actions, resume: &workspaceRuntime{panels: &saved.Panels}}
	b.restorePanels()
	roots := len(b.commands.order)
	_ = ui.NewTester(b.operationsView, 1100, 800)
	if b.actionView.filter != "saved-" || len(b.commands.order) != roots || !reflect.DeepEqual(b.operationsReadingValue().Position, saved.Panels.ActionsList) {
		t.Fatal("restore replayed or lost native list reading", b.operationsReadingValue(), saved.Panels.ActionsList, b.error)
	}
}
