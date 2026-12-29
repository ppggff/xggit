package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/operations"
	undostack "xggit/internal/feature/undo"
	"xggit/internal/feature/workspace"
	"xggit/internal/operation"
	"xggit/internal/operationsui"
	"xggit/internal/operationsview"

	"github.com/egoist/mygo/ui"
)

func operationsRecordFixture(t *testing.T) (*App, operation.Record, *ui.Tester) {
	t.Helper()
	a, s, _ := operationFixture(t)
	ensureUndoStorage(t, a)
	toggleFavoriteForTest(t, a, s, bookmark.Bookmark{Kind: "branch", Target: "refs/heads/main", Label: "main"})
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
	if err := tt.Click(operations.Kind(record.Kind, wordsIn("")) + " · " + operations.Status(record.Status, wordsIn(""))); err != nil {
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
	roots := a.commands.Len()
	if err := tt.Click("查看命令与状态"); err != nil {
		t.Fatal(err)
	}
	result, _ := a.UICommandResult(a.commands.LatestID())
	if a.commands.Len() != roots+1 || result.CommandID != "commands.open" || result.Status != "completed" || a.operations.State.Open() || a.commandPanel.ID() != "favorite.set" || cmdkernel.Key(a.prefs.Stars) != before || len(presentationFacts(result, "favorite.applied")) != 0 || len(presentationFacts(result, "panel.closed")) != 1 {
		t.Fatal("record inspect replayed or detached close", result.Status, result.Error, a.error, result.CommandID, a.operations.State.Open(), a.commandPanel.Open(), a.commandPanel.ID(), a.commands.Len()-roots)
	}
	if tt.HasText("操作历史") {
		t.Fatal("committed source close left its old projection onscreen")
	}
	auxiliaryRun(t, a, "panel.close", panelExample{Panel: "commands"})
	openTestPanel(t, a, "operations.open", cmdexec.Empty{})
	auxiliaryRun(t, a, "operations.select", logExample{Target: record.ID, Visible: cmdexec.Bool(true)})
	tt.Frame()
	if err := tt.Click(fmt.Sprintf("实际收据 · %d", record.Receipts.Summary().Count)); err != nil {
		t.Fatal(err)
	}
	if !a.operations.State.Open() || a.commandPanel.ID() != "operations.receipts" || a.commandPanel.Value("target") != record.ID {
		t.Fatal("receipt inspector changed source semantics", a.error)
	}
}
func TestOperationsUIHeaderKeyboardKeepsItsOwnFocus(t *testing.T) {
	a, record, tt := operationsRecordFixture(t)
	label := operations.Kind(record.Kind, wordsIn("")) + " · " + operations.Status(record.Status, wordsIn(""))
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if a.operations.State.Expanded() != record.ID || !tt.Focused(label) {
		t.Fatal("expanded header lost focus", a.operations.State.Expanded(), a.error)
	}
	tt.Key(0, ui.KeyEnter)
	if a.operations.State.Expanded() != "" {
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
	if len(a.operations.Summary(a.operationsHost()).Candidates) != 0 {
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
			roots, stars := a.commands.Len(), cmdkernel.Key(a.prefs.Stars)
			tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			tt.Frame()
			if a.commands.Len() != roots || cmdkernel.Key(a.prefs.Stars) != stars || s.undo.Len(false) != 1 {
				t.Fatal("pending inverse adopted new owner", a.error)
			}
			if err := tt.Click(label); err != nil || a.current().undo.Len(false) != 0 {
				t.Fatal("fresh inverse could not use new owner", err, a.error)
			}
		})
	}
}
func TestOperationsUIOldStoreAndCloseReopenCannotAdoptPendingRow(t *testing.T) {
	for _, mode := range []string{"store", "panel"} {
		t.Run(mode, func(t *testing.T) {
			a, record, tt := operationsRecordFixture(t)
			label := operations.Kind(record.Kind, wordsIn("")) + " · " + operations.Status(record.Status, wordsIn(""))
			bounds, ok := tt.Find(label)
			if !ok {
				t.Fatal("row missing")
			}
			var frame operationsFrame
			_ = ui.NewTester(func(c *ui.Context) { frame = a.operationsPanel(c) }, 1100, 800)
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
				auxiliaryRun(t, a, "panel.close", panelExample{Panel: "operations"})
				openTestPanel(t, a, "operations.open", cmdexec.Empty{})
			}
			roots := a.commands.Len()
			tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
			tt.Frame()
			if a.commands.Len() != roots || a.operations.State.Expanded() != "" {
				t.Fatal("pending row adopted replacement", a.error)
			}
			v := frame.Model.Values()
			if err := a.consumeOperations(frame, operationsui.Report{Reading: v.Reading, Actions: []operationsui.Action{{Kind: operationsview.Select, Source: "button", Scene: v.Scene, Token: v.Token, Target: record.ID, Enabled: true}}}); err == nil {
				t.Fatal("old report crossed replacement")
			}
		})
	}
}
func TestOperationsUICombinedUndoRedoConsumesStoredPayloads(t *testing.T) {
	a, p, _ := definitionFixture(t)
	s := a.current()
	id := saveSequence(t, a, `{"name":"UI favorites","undo":"group","steps":[`+favoriteSteps(p.CommitID())+`]}`)
	r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	if r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	before := undostack.SaveEntries(s.undo.Entries(false))
	installOperationsViewFixture(a)
	tt := ui.NewTester(a.operationsView, 1100, 800)
	if err := tt.Click("撤销 · UI favorites · 2/2"); err != nil {
		t.Fatal(err)
	}
	if s.undo.Len(false) != 0 || s.undo.Len(true) != 2 {
		t.Fatal("UI did not undo actual group", a.error)
	}
	if err := tt.Click("重做 · UI favorites · 2/2"); err != nil {
		t.Fatal(err)
	}
	if s.undo.Len(false) != 2 || s.undo.Len(true) != 0 || len(a.prefs.Stars[s.repo.Identity()]) != 0 {
		t.Fatal("UI did not redo actual group", a.error)
	}
	for i, entry := range s.undo.Entries(false) {
		if undostack.Key(entry) != undostack.Key(loadUndo(before)[i]) || entry.Group == nil || entry.Group.Root != r.RequestID {
			t.Fatal("UI inferred inverse instead of retaining original payload")
		}
	}
}
func TestOperationsUIFailedInspectionKeepsSourceAndMalformedTargetsFail(t *testing.T) {
	a, _, _ := operationFixture(t)
	id := seedOperation(a, "unknown", "old command", "/repo")
	a.actions.Command(id, "missing.command", "button", "old", json.RawMessage(`{}`), 0)
	installOperationsViewFixture(a)
	auxiliaryRun(t, a, "operations.select", logExample{Target: id, Visible: cmdexec.Bool(true)})
	tt := ui.NewTester(a.operationsView, 1100, 800)
	if err := tt.Click("查看命令与状态"); err != nil {
		t.Fatal(err)
	}
	r, _ := a.UICommandResult(a.commands.LatestID())
	if !strings.Contains(a.error, "原命令定义已不可用") || !a.operations.State.Open() || a.commandPanel.Open() || r.CommandID == "commands.open" {
		t.Fatal("failed original command closed source", r.Status, r.Error, r.CommandID, a.operations.State.Open(), a.commandPanel.Open(), a.commandPanel.ID(), a.error)
	}
	for _, args := range []string{`{"operation":"missing"}`, `{"operation":"` + id + `","target":"ui.state"}`, `{"operation":"` + id + `","fields":[{"name":"target","value":"x"}]}`} {
		r := a.ExecuteUICommand(a.pageCommandRequest("commands.open", args))
		if r.Status != "rejected" || !a.operations.State.Open() || a.commandPanel.Open() {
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
	if _, ok := a.operations.Retained(a.operationsHost(), id); !ok {
		t.Fatal("save failure discarded memory record")
	}
	if err := tt.Click(operations.Kind("favorite", wordsIn("")) + " · " + operations.Status("succeeded", wordsIn(""))); err != nil {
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
	auxiliaryRun(t, a, "operations.select", logExample{Target: record.ID, Visible: cmdexec.Bool(true)})
	tt.Frame()
	label := fmt.Sprintf("#7 %s · %s", operations.Task("load-history", wordsIn("")), operations.Outcome("running", wordsIn("")))
	roots := a.commands.Len()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if a.commands.Len() != roots+1 {
		t.Fatal("task diagnostics created detached roots")
	}
	execution := a.commands.Execution(a.commands.LatestID())
	r := wait(execution.Result.RequestID)
	if r.Status != "completed" || a.operations.State.Open() || !a.logs.Console().FromOperations || a.logs.Console().Action != record.ID || a.logs.Console().Task != "older-run/7" || len(presentationFacts(r, "operations.diagnostics.opened")) != 1 {
		t.Fatal("task link changed original run or close ownership", r.Status, r.Error, a.error)
	}
}

func TestOperationsUIReadingAndFilterRestoreWithoutReplay(t *testing.T) {
	a, _, _ := operationFixture(t)
	for i := 0; i < 100; i++ {
		seedOperation(a, "favorite", fmt.Sprint("saved-", i), "/repo")
	}
	installOperationsViewFixture(a)
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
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
	roots := b.commands.Len()
	_ = ui.NewTester(b.operationsView, 1100, 800)
	if b.operations.State.Query() != "saved-" || b.commands.Len() != roots || !reflect.DeepEqual(b.operations.Save(b.operationsHost()).ActionsList, saved.Panels.ActionsList) {
		t.Fatal("restore replayed or lost native list reading", b.operations.Save(b.operationsHost()), saved.Panels.ActionsList, b.error)
	}
}

func TestUndoNoticeComesFromTheRepositoryFirst(t *testing.T) {
	a, s, _ := operationFixture(t)
	if got := a.undoNotice(s); got != "" {
		t.Error("nothing to undo", got)
	}
	add := undoCommand{Stored: savedUndo{Kind: "favorite", Bookmark: bookmark.Bookmark{Kind: "branch", Target: "refs/heads/main", Label: "main"}}}
	s.undo = undostack.FromStacks[undoCommand]([]undoCommand{add}, s.undo.Entries(true))
	if got := a.undoNotice(s); got != "收藏已变化，无法恢复此操作" {
		t.Error("undo", got)
	}
	s.undo = undostack.FromStacks[undoCommand](nil, []undoCommand{{Stored: savedUndo{Kind: "unknown"}}})
	if got := a.undoNotice(s); got != "逆向载荷无效或不支持" {
		t.Error("redo", got)
	}
	s.undo = undostack.FromStacks[undoCommand](s.undo.Entries(false), []undoCommand{add})
	if got := a.undoNotice(s); got != "" {
		t.Error("redo is possible", got)
	}
	s.undoRun.progress = s.undoRun.progress.Finished("canceled")
	const canceledNotice = "逆向执行未完成，已发布的实际效果已保留"
	if got := a.undoNotice(s); got != canceledNotice {
		t.Error("own notice", got)
	}
	installOperationsViewFixture(a)
	if tt := ui.NewTester(a.operationsView, 1100, 800); !tt.HasText(canceledNotice) {
		t.Error("the window hides the notice", tt.Texts())
	}
}

func TestInverseNamesItsOperationAndOwner(t *testing.T) {
	a, s, _ := operationFixture(t)
	add := undoCommand{Stored: savedUndo{Kind: "favorite", Bookmark: bookmark.Bookmark{Kind: "branch", Target: "refs/heads/main", Label: "main"}}}
	remove := add
	remove.WasStarred = true
	for _, tc := range []struct {
		cmd  undoCommand
		want string
	}{{add, "撤销 · 添加收藏 · main"}, {remove, "撤销 · 取消收藏 · main"}, {undoCommand{Stored: savedUndo{Kind: "close-page"}}, "撤销 · " + operations.Kind("close-page", wordsIn(""))}} {
		s.undo = undostack.FromStacks[undoCommand]([]undoCommand{tc.cmd}, s.undo.Entries(true))
		v := a.operationsInverse(s, false, wordsIn(""))
		if v.Label != tc.want || v.Token == "" || v.Token != a.undoState(s).Token {
			t.Error(v, tc.want)
		}
	}
	s.undo = undostack.FromStacks[undoCommand](nil, s.undo.Entries(true))
	v := a.operationsInverse(s, true, wordsIn(""))
	if v.Label != "重做" || v.Enabled || v.Reason != "没有可撤销的操作" {
		t.Error("nothing to redo", v)
	}
	s.commandEpoch++
	if next := a.operationsInverse(s, true, wordsIn("")); next.Identity == v.Identity {
		t.Error("another epoch has the same identity")
	}
	if none := a.operationsInverse(nil, false, wordsIn("")); none.Enabled || none.Token != "" {
		t.Error("without a repository", none)
	}
}

func inverseReport(frame operationsFrame, token string) operationsui.Report {
	v := frame.Model.Values()
	return operationsui.Report{Reading: v.Reading, Actions: []operationsui.Action{{Kind: operationsview.Undo, Source: "button", Scene: v.Scene, Token: v.Token, Inverse: token, Enabled: true}}}
}

func TestInverseNeedsItsRepositoryEpochAndState(t *testing.T) {
	a, _, _ := operationsRecordFixture(t)
	draw := func() (frame operationsFrame) {
		_ = ui.NewTester(func(c *ui.Context) { frame = a.operationsPanel(c) }, 1100, 800)
		return
	}
	frame := draw()
	token := frame.Model.Values().Undo.Token
	s := a.current()
	refused := func(name string, f operationsFrame, token string) {
		t.Helper()
		if err := a.consumeOperations(f, inverseReport(f, token)); err == nil || err.Error() != "原逆向仓库已变化" {
			t.Error(name, err)
		}
	}
	none := frame
	none.owner = nil
	refused("no repository", none, token)
	refused("another state", frame, "older")
	s.commandEpoch++
	refused("another epoch", frame, token)
	s.commandEpoch--
	copy := *s
	a.sessions.Replace(a.sessions.Index(), &copy)
	refused("another repository", frame, token)
	a.sessions.Replace(a.sessions.Index(), s)
	if err := a.consumeOperations(frame, inverseReport(frame, token)); err != nil || s.undo.Len(false) != 0 {
		t.Error("refused", err)
	}
}

// Only a filter lets the controls behind it in the same frame go on.
func TestControlsOfOneFrameGoOnAfterAFilter(t *testing.T) {
	a, record, _ := operationsRecordFixture(t)
	draw := func() (frame operationsFrame, v operationsview.Values) {
		_ = ui.NewTester(func(c *ui.Context) { frame = a.operationsPanel(c) }, 1100, 800)
		return frame, frame.Model.Values()
	}
	frame, v := draw()
	query := operationsui.Action{Kind: operationsview.Filter, Name: "query", Source: "internal", Scene: v.Scene, Token: v.Token, Value: "main", Enabled: true}
	open := operationsui.Action{Kind: operationsview.Select, Source: "button", Scene: v.Scene, Token: v.Token, Target: record.ID, Enabled: true}
	if err := a.consumeOperations(frame, operationsui.Report{Reading: v.Reading, Actions: []operationsui.Action{query, open}}); err != nil {
		t.Fatal(err)
	}
	if a.operations.State.Query() != "main" || a.operations.State.Expanded() != record.ID {
		t.Error("the second control was dropped", a.operations.State)
	}
	frame, v = draw()
	open.Token, open.Enabled, query.Token, query.Value = v.Token, false, v.Token, ""
	if err := a.consumeOperations(frame, operationsui.Report{Reading: v.Reading, Actions: []operationsui.Action{open, query}}); err != nil {
		t.Fatal(err)
	}
	if a.operations.State.Query() != "main" || a.operations.State.Expanded() != "" {
		t.Error("a control went on after a record was closed", a.operations.State)
	}
}

func TestDiagnosticsNeedAWindowOrItsPoster(t *testing.T) {
	a, _, _ := operationFixture(t)
	if a.operationsHost().Windowed() {
		t.Error("no window")
	}
	a.uiPost = func(func()) {}
	if !a.operationsHost().Windowed() {
		t.Error("a poster is enough")
	}
}

// The position on screen may be ahead of the one that the last frame reported.
func TestWindowSavesThePositionOnScreen(t *testing.T) {
	a, _, _ := operationFixture(t)
	for i := range 100 {
		seedOperation(a, "favorite", fmt.Sprint("saved-", i), "/repo")
	}
	installOperationsViewFixture(a)
	drawn := true
	tt := ui.NewTester(func(c *ui.Context) {
		if drawn {
			a.operationsView(c)
			return
		}
		a.operationsUI.Render(c, a.operationsPanel(c).Model)
	}, 1100, 800)
	list, ok := tt.Find("用户操作列表")
	if !ok {
		t.Fatal("no list")
	}
	drawn = false
	tt.Scroll(list.X+list.W/2, list.Y+list.H/2, 0, 240)
	tt.Frame()
	if at := a.operations.Save(a.operationsHost()).ActionsList; at.Row == 0 && at.Offset == 0 {
		t.Error("the position on screen is not saved", at)
	}
}
