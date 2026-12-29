package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/sidebar"
	"xggit/internal/operation"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func sidebarFixture(t *testing.T) *App {
	t.Helper()
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := navFixture()
	a.commands.run = operation.Token()
	ensureUndoStorage(t, a)
	return a
}
func sidebarRun(t *testing.T, a *App, id string, args sidebarInput) cmdexec.Result {
	t.Helper()
	if args.Page == "" {
		args.Page = a.current().current().ID()
	}
	result := a.ExecuteUICommand(a.pageExportRequest(id, args))
	if result.Status != "completed" {
		t.Fatal(id, result.Status, result.Error)
	}
	return result
}

func TestSidebarProjectionIsDetachedAndQueriesDoNotInstallDefaults(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	a.UIState()
	before := a.UIState().Token
	rows, view := a.sidebarRowsSnapshot(s)
	if !view.Closed("BRANCHES") || len(rows) == 0 {
		t.Fatal("default projection missing")
	}
	view.Collapsed["BRANCHES"] = false
	view.FilterCollapsed = map[string]bool{"injected": true}
	rows[0].Target = "injected"
	a.sideRows(s)
	a.sidebarProjectionToken(s)
	state := a.UIState()
	if s.current().sidebar.Collapsed() != nil || s.current().sidebar.FilterCollapsed() != nil || s.current().sidebar.Cursor() != "" || state.Token != before || a.commands.Len() != 0 || a.bindingFactory != nil {
		t.Fatal("query installed defaults, shared state, commands or an executor")
	}
	if !slices.Contains(state.Repositories[0].SidebarCollapsed, "BRANCHES") || state.Repositories[0].SidebarToken == "" {
		t.Fatal("query omitted effective defaults/token")
	}
	next, _ := a.sidebarRowsSnapshot(s)
	if next[0].Target == "injected" {
		t.Fatal("row projection aliases model")
	}
}

func TestSidebarFormalFactsAndSavedValuesUseOriginalRepository(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	before := a.UIState().Repositories[0].SidebarToken
	r := sidebarRun(t, a, "tree.expand", sidebarInput{Tree: "sidebar", Expanded: cmdexec.Bool(true), ProjectionToken: before})
	if len(presentationFacts(r, "sidebar.expansion.applied")) != 1 || len(r.Tasks) != 0 || a.bindingFactory != nil || r.Target.Owner.PageID != s.current().ID() || r.Target.Owner.RepoIdentity != s.repo.Identity() {
		t.Fatal("expansion did not use a formal repository-only publication", r.Status)
	}
	token := a.UIState().Repositories[0].SidebarToken
	stale := a.ExecuteUICommand(a.pageExportRequest("tree.expand", treeExample{Page: s.current().ID(), Tree: "sidebar", Expanded: cmdexec.Bool(false), ProjectionToken: before}))
	if stale.Status != "rejected" || a.UIState().Repositories[0].SidebarToken != token {
		t.Fatal("stale sidebar projection admitted")
	}
	r = sidebarRun(t, a, "sidebar.navigate", sidebarInput{Direction: "next", ProjectionToken: token})
	if len(presentationFacts(r, "sidebar.cursor.applied")) != 1 || s.current().sideReading.Cursor() != 0 || s.current().sidebar.Cursor() != sidebar.RowKey(s.current().sidebarRows.At(0)) {
		t.Fatal("formal first cursor skipped or lacked actual fact")
	}
	raw, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Sessions) != 1 || saved.Sessions[0].Pages[0].Sidebar.Cursor != s.current().sidebar.Cursor() || !reflect.DeepEqual(saved.Sessions[0].Pages[0].Sidebar.Collapsed, s.current().sidebar.Collapsed()) {
		t.Fatal("saved state did not consume actual publication")
	}
	result, _ := a.UICommandResult(r.RequestID)
	sidebar.InteractionFact.In(*result.Target).Cursor = "external"
	again, _ := a.UICommandResult(r.RequestID)
	if sidebar.InteractionFact.In(*again.Target).Cursor == "external" {
		t.Fatal("public target aliases execution")
	}
}

func TestSidebarSaveFailureRetainsActualPrefixAndOldSnapshot(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(workspacePath(), "session.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(workspacePath(), 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(workspacePath(), 0700) })
	r := a.ExecuteUICommand(a.pageExportRequest("tree.expand", treeExample{Page: s.current().ID(), Tree: "sidebar", Expanded: cmdexec.Bool(true)}))
	if r.Status != "failed" || r.Error == nil || r.Error.Code != "sidebar_save_failed" || len(presentationFacts(r, "sidebar.expansion.applied")) != 1 || s.current().sidebar.Closed("BRANCHES") {
		t.Fatal("save failure lost actual prefix or hid failure", r.Status, r.Error)
	}
	after, err := os.ReadFile(path)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("save failure destroyed prior checkpoint", err)
	}
	records := a.operationStore().Snapshot()
	record := records[len(records)-1]
	if record.Status != "partial" || !record.AfterApplied || record.Receipts == nil || len(record.Receipts.Items) != 1 || record.Receipts.Items[0].Effects[0].Kind != "sidebar.expansion.applied" {
		t.Fatal("actual failure prefix absent from operation record", record.Status, record.AfterApplied)
	}
	if err = os.Chmod(workspacePath(), 0700); err != nil {
		t.Fatal(err)
	}
	if err = a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	a.resume.store.Close()
	b := &App{prefs: defaults()}
	b.loadWorkspace()
	defer b.resume.store.Close()
	if b.resume.blocked || len(b.prefs.OpenSessions) != 1 || b.prefs.OpenSessions[0].Collapsed["BRANCHES"] || b.commands.Count() != 0 || b.openJob.Busy {
		t.Fatal("snapshot recovery replayed action or lost actual expansion", b.error)
	}
}

func TestSidebarIntentRejectsReplacedOwnersAndChangedProjection(t *testing.T) {
	for _, change := range []string{"session", "projection", "store"} {
		t.Run(change, func(t *testing.T) {
			a := sidebarFixture(t)
			s := a.current()
			s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
			v, err := a.resolveSidebarInteraction(s, s.current(), false, "", "", "", cmdexec.Bool(true))
			if err != nil {
				t.Fatal(err)
			}
			intent, err := a.coordinateSidebar(v, nil)
			if err != nil {
				t.Fatal(err)
			}
			prepared := prepareFeatureIntent("tree.expand", availabilityContext{App: a, owner: s, page: s.current()}.sidebarHost(), intent, commandInvocation{})
			e, err := prepared.start(cmdexec.Result{Version: 1, RequestID: newCommandRequestID(), CommandID: "tree.expand"})
			if err != nil {
				t.Fatal(err)
			}
			a.commands.active = e
			switch change {
			case "session":
				next := *s
				next.commandEpoch = historyCommandIdentity.Add(1)
				a.sessions = workspacenav.Of(&next)
			case "projection":
				s.current().sidebar = s.current().sidebar.WithFilter("newer unsubmitted sidebar filter")
			case "store":
				next := *a.resume
				a.resume = &next
			}
			before := cmdkernel.Key(captureSessionReading(s))
			if err = a.applySidebarInteraction(e); err == nil || len(e.Kernel.Result.Receipts) != 0 || cmdkernel.Key(captureSessionReading(s)) != before {
				t.Fatal("prepared state reached a replaced owner or projection")
			}
			e.Kernel.Cancel("superseded", "test owner changed")
			if v.owner != nil || v.store != nil || !reflect.DeepEqual(v.plan, sidebar.Interaction{}) {
				t.Fatal("terminal inverse retained authority")
			}
		})
	}
}

func TestSidebarUnknownLeafAndMissingAuthorityNeverFallBack(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	b := bookmark.Bookmark{Kind: "unregistered", Target: "missing", Label: "unknown leaf"}
	a.prefs.Stars[s.repo.Identity()] = []bookmark.Bookmark{b}
	rows, _ := a.sidebarRowsSnapshot(s)
	key := ""
	for _, row := range rows {
		if row.Kind == b.Kind {
			key = sidebar.RowKey(row)
		}
	}
	before := cmdkernel.Key(captureSessionReading(s))
	r := a.ExecuteUICommand(a.pageExportRequest("sidebar.navigate", sidebarInput{Direction: "activate", Target: key}))
	if key == "" || r.Status != "rejected" || len(r.Receipts) != 0 || a.bindingFactory != nil || cmdkernel.Key(captureSessionReading(s)) != before {
		t.Fatal("unknown leaf entered implicit navigation", r.Status, r.Error)
	}
	a.resume.blocked = true
	r = a.ExecuteUICommand(a.pageExportRequest("sidebar.navigate", sidebarInput{Direction: "next"}))
	if r.Status != "rejected" || s.current().sidebar.Cursor() != "" {
		t.Fatal("missing necessary state authority was ignored")
	}
}

func TestSidebarFrameDoesNotPublishCursorRemapDuringRendering(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	s.current().sidebar = s.current().sidebar.WithCollapsed(map[string]bool{})
	s.current().sidebar = s.current().sidebar.WithCursor("removed-row")
	tt := ui.NewTester(func(c *ui.Context) { a.sidebar(c, s) }, 300, 700)
	if s.current().sidebar.Cursor() != "removed-row" || s.current().sideReading.Cursor() != 0 {
		t.Fatal("rendering wrote business selection instead of deriving cursor", s.current().sidebar.Cursor(), s.current().sideReading.Cursor())
	}
	if err := tt.Click("折叠侧栏分组"); err != nil {
		t.Fatal(err)
	}
	rows, view := a.sidebarRowsSnapshot(s)
	if !sidebar.AllCollapsed(rows, view) || s.current().sidebar.Cursor() == "removed-row" {
		t.Fatal("formal expansion did not publish actual cursor prefix", a.error)
	}
}
