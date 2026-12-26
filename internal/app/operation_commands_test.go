package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"xggit/internal/bookmark"
	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/operations"
	"xggit/internal/feature/versions"
	"xggit/internal/operation"

	"github.com/egoist/mygo/ui"
)

func seedOperation(a *App, kind, target, path string) string {
	s := a.operationStore()
	id := s.Begin(kind, target, "Repo", path, nil)
	s.Finish(id, "succeeded", nil, true)
	return id
}

func TestAcceptanceBuildDefaultStateDirectoryIsIsolated(t *testing.T) {
	prior := buildinfo.StateDirectory
	t.Cleanup(func() { buildinfo.StateDirectory = prior })
	isolated := t.TempDir()
	buildinfo.StateDirectory = isolated
	t.Setenv("XGGIT_STATE_DIR", "")
	if prefPath() != filepath.Join(isolated, "settings.json") {
		t.Fatal("bundle default ignored")
	}
	explicit := t.TempDir()
	t.Setenv("XGGIT_STATE_DIR", explicit)
	if prefPath() != filepath.Join(explicit, "settings.json") {
		t.Fatal("explicit directory ignored")
	}
}

func TestOperationControlsStableTargetsTokensAndBoundedQueries(t *testing.T) {
	a, _, _ := operationFixture(t)
	id := seedOperation(a, "favorite", "refs/heads/main", "/repo")
	other := seedOperation(a, "search", "other", "/other")
	installOperationsViewFixture(a)
	before := a.UIState()
	auxiliaryRun(t, a, "operations.filter", cmdexec.Args{Query: cmdexec.Text("main"), Scope: "repository", Result: "all", ProjectionToken: before.Operations.Token})
	v := a.UIState().Operations
	if v.Query != "main" || v.Scope != "repository" || v.Visible != 1 || v.Candidates[0].ID != id {
		t.Fatal(v)
	}
	r := auxiliaryRun(t, a, "operations.select", cmdexec.Args{Target: id, Visible: cmdexec.Bool(true), ProjectionToken: v.Token})
	if a.operations.State.Expanded() != id || len(presentationFacts(r, "operations.view.applied")) != 1 {
		t.Fatal(r)
	}
	view := a.UIState().Operations
	for _, raw := range []string{`{"query":"partial","scope":"bad"}`, `{"query":"partial","projectionToken":"stale"}`} {
		r := a.ExecuteUICommand(a.pageCommandRequest("operations.filter", raw))
		if r.Status != "rejected" || !reflect.DeepEqual(view, a.UIState().Operations) {
			t.Fatal("rejected candidate changed view", r)
		}
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("operations.select", `{"target":"missing"}`)); r.Status != "rejected" || a.operations.State.Expanded() != id {
		t.Fatal(r)
	}
	// Expansion belongs to the record and survives a filter hiding its row.
	auxiliaryRun(t, a, "operations.filter", cmdexec.Args{Query: cmdexec.Text("other"), Scope: "all"})
	if a.UIState().Operations.Expanded != id || a.UIState().Operations.Candidates[0].ID != other {
		t.Fatal("filter lost identity")
	}
	auxiliaryRun(t, a, "operations.filter", cmdexec.Args{Query: cmdexec.Text("")})
	auxiliaryRun(t, a, "operations.select", cmdexec.Args{Target: id, Visible: cmdexec.Bool(false)})
	if a.operations.State.Expanded() != "" {
		t.Fatal("collapse ignored")
	}
	// Descriptive recording does not fabricate a global UI model mutation.
	before = a.UIState()
	seedOperation(a, "favorite", "same UI", "/repo")
	after := a.UIState()
	if before.Token != after.Token || before.Operations.Token == after.Operations.Token {
		t.Fatal("collection version leaked into global model token")
	}
	after.Operations.Candidates[0].Target = "mutated query"
	if a.UIState().Operations.Candidates[0].Target == "mutated query" {
		t.Fatal("query aliases")
	}
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "operations"})
	closed := a.UIState().Operations
	if closed.CandidatesAvailable || len(closed.Candidates) != 0 || closed.Retained == 0 {
		t.Fatal("closed query copied record payloads", closed)
	}
}

func TestOperationControlsClearRemovesOwnRecordPreservesUndoAndReads(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(map[bool]string{true: "recording", false: "disabled"}[enabled], func(t *testing.T) {
			a, s, p := operationFixture(t)
			id := seedOperation(a, "favorite", "main", "/repo")
			installOperationsViewFixture(a)
			setHistory(a, func(v *operations.SavedHistory) { v.ActionExpanded = id })
			a.actions.SetEnabled(enabled)
			canceled := 0
			s.undoRun.cancel = func() { canceled++ }
			p.fileJob = cmdexec.Slot{Busy: true, Seq: 10}
			undo := a.UIState().Repositories[0].Undo
			r := auxiliaryRun(t, a, "operations.clear", cmdexec.Args{ProjectionToken: a.operations.Token(a.operationsHost())})
			if len(a.actions.Snapshot()) != 0 || a.operations.State.Expanded() != "" || !p.fileJob.Busy || p.fileJob.Seq != 10 || canceled != 0 || a.UIState().Repositories[0].Undo.Digest != undo.Digest {
				t.Fatal("clear changed business state", r)
			}
			fs := presentationFacts(r, "operations.history.cleared")
			want := 1
			if enabled {
				want++
			}
			if len(fs) != 1 || feature.PanelFact.In(fs[0].Before).Count != want || feature.PanelFact.In(fs[0].After).Count != 0 {
				t.Fatal("not actual retained clear count", r)
			}
			// A later task completion for a removed record cannot recreate it.
			a.actions.Finish(id, "succeeded", nil, true)
			if len(a.actions.Snapshot()) != 0 {
				t.Fatal("late finish reinserted history")
			}
			s.undoRun.cancel = nil
		})
	}
}

func TestOperationControlsRecoveryDoesNotExecuteAndExpiredRecordIsSafe(t *testing.T) {
	a, _, _ := operationFixture(t)
	id := seedOperation(a, "favorite", "main", "/repo")
	installOperationsViewFixture(a)
	auxiliaryRun(t, a, "operations.select", cmdexec.Args{Target: id})
	auxiliaryRun(t, a, "operations.filter", cmdexec.Args{Query: cmdexec.Text("hidden draft"), Scope: "repository", Result: "abnormal"})
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}}
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var w workspaceState
	if json.Unmarshal(data, &w) != nil {
		t.Fatal("snapshot")
	}
	b := &App{prefs: a.prefs, actions: a.actions, resume: &workspaceRuntime{panels: &w.Panels}}
	b.restorePanels()
	if b.operations.State.Query() != "hidden draft" || b.operations.State.Result() != "abnormal" || b.operations.State.Scope() != "repository" || b.operations.State.Expanded() != id || len(b.commands.executions) != 0 || b.logs.State.Open() {
		t.Fatal("restored action replayed/lost")
	}
	if b.UIState().Operations.Token == a.UIState().Operations.Token {
		t.Fatal("collection CAS survived restart")
	}
	b.actions.Clear()
	c := &App{prefs: a.prefs, actions: b.actions, resume: &workspaceRuntime{panels: &w.Panels}}
	c.restorePanels()
	if c.operations.State.Expanded() != "" || c.operations.State.Query() != "hidden draft" {
		t.Fatal("expired ID reselected or drafts cleared")
	}
}

func TestOperationControlsDiagnosticsUsesRecordedRunAndRejectsForeignTask(t *testing.T) {
	a, _, _ := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	id := seedOperation(a, "search", "main", "/repo")
	a.actions.Task(id, "load-history", "older-run", 7)
	a.actions.Task(id, "load-history", "other-run", 7)
	showHistory(a, true)
	setLogs(a, func(v *logs.Saved) {
		v.Logs.Query, v.DiagnosticRepository, v.DiagnosticFilter = "stale", "wrong", "仅异常"
	})
	token := a.operations.Token(a.operationsHost())
	r := a.ExecuteUICommand(a.pageCommandRequest("operations.diagnostics", `{"target":"`+id+`","task":"foreign/7"}`))
	if r.Status != "rejected" || !a.operations.State.Open() || a.logs.State.Query() != "stale" {
		t.Fatal(r)
	}
	r = a.ExecuteUICommand(a.pageCommandRequest("operations.diagnostics", string(cmdexec.EncodeArgs(cmdexec.Args{Target: id, Task: "older-run/7", ProjectionToken: token}))))
	if r.Status != "accepted" {
		t.Fatalf("%+v %v", r, r.Error)
	}
	if done := wait(r.RequestID); done.Status != "completed" {
		t.Fatal(done)
	}
	if a.operations.State.Open() || !a.logs.State.Open() || !a.logs.Console().FromOperations || a.logs.Console().Action != id || a.logs.Console().Task != "older-run/7" || a.logs.State.Query() != "" || logState(a).Source != "all" {
		t.Fatal("wrong association")
	}
	result, _ := a.UICommandResult(r.RequestID)
	if len(presentationFacts(result, "operations.diagnostics.opened")) != 1 {
		t.Fatal("lost fact", result)
	}
}

func TestOperationControlsCapacityRechecksSelectedRecord(t *testing.T) {
	a, _, _ := operationFixture(t)
	id := seedOperation(a, "favorite", "oldest", "/repo")
	for i := 1; i < operation.Capacity; i++ {
		seedOperation(a, "favorite", "other", "/repo")
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("operations.select", string(cmdexec.EncodeArgs(cmdexec.Args{Target: id}))))
	if r.Status != "failed" || a.operations.State.Expanded() != "" || len(r.Receipts) != 0 {
		t.Fatal("own record eviction left stale selection", r)
	}
	installOperationsViewFixture(a)
	v := a.UIState().Operations
	if len(v.Candidates) != 128 || v.Omitted != operation.Capacity-128 {
		t.Fatal("unbounded query", v.Visible, v.Omitted)
	}
}

func TestOperationControlsClearRepairsCorruptHistoryWithRecordingDisabled(t *testing.T) {
	a, _, _ := operationFixture(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "history.json"), []byte("owned corrupt fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	a.actions = operation.Open(dir)
	a.actions.SetEnabled(false)
	if a.actions.Status() != "read-failed" {
		t.Fatal(a.actions.Status())
	}
	r := auxiliaryRun(t, a, "operations.clear", cmdexec.Args{})
	if len(presentationFacts(r, "operations.history.cleared")) != 1 {
		t.Fatal("recovery clear skipped", r)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if !a.actions.Close(ctx) {
		t.Fatal("timed out closing operation store")
	}
	b := operation.Open(dir)
	defer b.Close(ctx)
	if b.Status() != "" || len(b.Snapshot()) != 0 {
		t.Fatal("explicit clear did not unblock persistence", b.Status())
	}
}

func TestOperationControlsWidgetsAndUndoUseStableCommands(t *testing.T) {
	a, s, _ := operationFixture(t)
	ensureUndoStorage(t, a)
	toggleFavoriteForTest(t, a, s, bookmark.Bookmark{Kind: "branch", Target: "refs/heads/main", Label: "main"})
	id := seedOperation(a, "favorite", "main", "/repo")
	installOperationsViewFixture(a)
	a.refreshTheme()
	bounds := map[string]ui.Rect{}
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginWorkspaceFrame()
		c.SetTheme(a.colors.Theme())
		a.operationsView(c)
		a.endWorkspaceFrame(c)
		for _, key := range a.keyboardUI.InputKeys() {
			bounds[key], _ = a.keyboardUI.InputBounds(key)
		}
	}, 1100, 800)
	tt.Frame()
	tt.Frame()
	r := bounds["operations/filter"]
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Type("main")
	if a.operations.State.Query() != "main" {
		t.Fatal("input")
	}
	last := func() string {
		return a.commands.executions[a.commands.order[len(a.commands.order)-1]].Result.CommandID
	}
	if last() != "operations.filter" {
		t.Fatal("filter bypass")
	}
	if err := tt.Click("清除操作搜索"); err != nil || a.operations.State.Query() != "" {
		t.Fatal(err)
	}
	auxiliaryRun(t, a, "operations.select", cmdexec.Args{Target: id})
	tt.Frame()
	// The favorite created before opening the modal retains its real inverse.
	tt.Frame()
	if err := tt.Click("撤销 · 添加收藏 · main"); err != nil {
		t.Fatal(err)
	}
	if last() != "history.undo" {
		t.Fatal("Undo button bypassed stable request", last())
	}
	before := len(a.actions.Snapshot())
	if err := tt.Click("清空操作记录"); err != nil || len(a.actions.Snapshot()) != before {
		t.Fatal("missing clearance confirmation", err)
	}
	if err := tt.ChooseMenuItem(fmt.Sprintf("确认清空所有仓库的 %d 条操作记录", before)); err != nil || len(a.actions.Snapshot()) != 0 || last() != "operations.clear" {
		t.Fatal("clear bypass", err)
	}
}

func TestModalDismissalsShareFeatureCommandsAndKeepSideEffects(t *testing.T) {
	for _, mode := range []string{"catalog", "theme", "diagnostics", "diagnostic-detail", "version-files", "updates"} {
		for _, background := range []bool{false, true} {
			t.Run(mode+map[bool]string{false: "/escape", true: "/background"}[background], func(t *testing.T) {
				a, s, _ := operationFixture(t)
				a.refreshTheme()
				undoCanceled := 0
				var draw func(*ui.Context)
				var want string
				owned := cmdexec.Slot{Busy: true, Seq: 8, Cancel: func() {}}
				switch mode {
				case "catalog":
					setCatalogOpen(a, true)
					*a.catalog.Slot() = owned
					a.catalog.Verifying(true) // The fixture slot belongs to this modal.
					draw = a.catalogView
					want = "catalog.open"
				case "theme":
					installSettingsViewFixture(a)
					themeRun(t, a, "theme.editor", cmdexec.Args{})
					fileSelectionQueue(a)
					if r := a.ExecuteUICommand(a.pageExportRequest("theme.import", cmdexec.Args{Path: "/missing"})); r.Status != "accepted" {
						t.Fatal(r)
					}
					draw = a.themeEditorView
					want = "theme.cancel"
				case "diagnostics":
					setLogs(a, func(v *logs.Saved) { v.Diagnostics = true })
					*logFollow(a) = owned
					draw = a.logsView
					want = "diagnostics.close"
				case "diagnostic-detail":
					setLogs(a, func(v *logs.Saved) { v.Diagnostics = true })
					setLogs(a, func(v *logs.Saved) { v.Logs.DetailOpen = true })
					*logFollow(a) = owned
					draw = a.logRecordView
					want = "diagnostics.detail.close"
				case "version-files":
					a.restoreVersions(versions.Saved{Present: true, Open: true, Common: s.repo.Identity(), Worktree: s.repo.Path, Source: versionsRepository{a, s}.Source().Catalog})
					s.versionFilesJob = owned
					draw = a.versionsView
					want = "navigation.files.close"
				case "updates":
					openUpdates(a, true)
					a.updates.State = a.updates.State.WithInstalling(true)
					*a.updates.Task() = owned
					draw = a.updatesView
					want = "panel.close"
				}
				tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); ui.Box(c).Fill(); draw(c) }, 1200, 850)
				tt.Frame()
				tt.Frame()
				s.undoRun.cancel = func() { undoCanceled++ }
				if background {
					tt.ClickAt(3, 3)
				} else {
					tt.Key(0, ui.KeyEscape)
				}
				if len(a.commands.order) == 0 {
					t.Fatal("dismissal bypassed command")
				}
				last := a.commands.executions[a.commands.order[len(a.commands.order)-1]].Result
				if last.CommandID != want || last.Status != "completed" {
					t.Fatalf("%s: %+v %v", want, last, last.Error)
				}
				if undoCanceled != 0 {
					t.Fatal("panel dismissal canceled workspace Undo")
				}
				s.undoRun.cancel = nil
				switch mode {
				case "catalog":
					if shownCatalog(a).Open || a.catalog.Slot().Busy {
						t.Fatal("catalog close lost cancel")
					}
				case "theme":
					if a.themes.State.Open() || a.chooseJob.Busy || !a.settings.State.Open() {
						t.Fatal("theme close skipped import/settings")
					}
				case "diagnostics":
					if a.logs.State.Open() || logFollow(a).Busy {
						t.Fatal("console close lost cancel")
					}
				case "diagnostic-detail":
					if a.logs.State.DetailOpen() || !a.logs.State.Open() || !logFollow(a).Busy {
						t.Fatal("detail close affected console")
					}
				case "version-files":
					if versionWindow(a).Open || s.versionFilesJob.Busy {
						t.Fatal("files close lost cancel")
					}
				case "updates":
					if a.updates.State.Open() || !a.updates.State.Installing() || !a.updates.Task().Busy {
						t.Fatal("close canceled update")
					}
				}
			})
		}
	}
}
