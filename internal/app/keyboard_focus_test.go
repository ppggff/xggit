package app

import (
	"encoding/json"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/sidebar"
	"xggit/internal/feature/workspace"
	"xggit/internal/gitread"
	"xggit/internal/stdreader"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func keyboardFixture(t *testing.T) (*App, *session, *page, *ui.Tester) {
	a, s, p := operationFixture(t)
	a.loadWorkspace()
	t.Cleanup(func() { a.resume.store.Close() })
	a.refreshTheme()
	s.current().sidebar = s.current().sidebar.WithCollapsed(map[string]bool{})
	s.refs = []gitread.Ref{{Name: "refs/heads/main", Kind: "branch"}, {Name: "refs/heads/topic/one", Kind: "branch"}}
	p.installPageState(p.WithCommit(gitread.Commit{OID: strings.Repeat("a", 40), Message: "fixture"}))
	p.files = p.files.WithFiles([]gitread.File{{Path: "test.go", Status: "M"}}, p.Mode() == 1)
	p.installPageState(p.WithFile(p.files.Files()[0]))
	p.installPageState(p.WithPath("test.go"))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	setBodySourceFixture(p, textCode("test.go", []byte("package main\n")))
	setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer("old\n"), New: editor.NewBuffer("new\n")}})
	installFileBodyFixture(p)
	tt := ui.NewTester(a.view, 1100, 800)
	tt.Frame()
	return a, s, p, tt
}
func settleKeyboard(tt *ui.Tester) { tt.Frame(); tt.Frame(); tt.Frame() }
func TestKeyboardRegionCommandsAndShortcuts(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	for _, spec := range []struct {
		target string
		key    ui.Key
		mods   ui.Modifiers
	}{{"sidebar", ui.Key1, ui.Cmd}, {"history", ui.Key2, ui.Cmd}, {"files", ui.Key3, ui.Cmd}, {"content", ui.Key4, ui.Cmd}, {"history-search", ui.KeyF, ui.Cmd}, {"file-filter", ui.KeyF, ui.Cmd | ui.Shift}} {
		themeRun(t, a, "ui.focus", panelExample{Target: spec.target})
		settleKeyboard(tt)
		if got := a.UIState().Focus; got.Region != spec.target || got.PendingKey != "" {
			t.Fatalf("%s command: %+v", spec.target, got)
		}
		// Leave the target first; each shortcut must cause an actual transfer.
		themeRun(t, a, "ui.focus", panelExample{Target: "sidebar-filter"})
		settleKeyboard(tt)
		tt.Key(spec.mods, spec.key)
		settleKeyboard(tt)
		if got := a.UIState().Focus.Region; got != spec.target {
			t.Fatalf("shortcut %s: %s", spec.target, got)
		}
	}
	tt.Type("unsubmitted")
	if p.files.Options().Filter() != "unsubmitted" || p.timeline.Query().Text != "" {
		t.Fatal("focus executed a search or lost input")
	}
	p.installPageState(p.WithPreview(1))
	themeRun(t, a, "ui.focus", panelExample{Target: "content"})
	settleKeyboard(tt)
	if a.UIState().Focus.Key != pageFocusKey(p, "code") {
		t.Fatal("source focus")
	}
}
func TestKeyboardFocusRevealsPanelsAndRejectsUnavailableTargets(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	a.prefs.SidebarHidden = true
	p.info = p.info.WithHidden(true)
	p.files = p.files.WithHidden(true)
	p.info = p.info.WithFocused(true)
	themeRun(t, a, "ui.focus", panelExample{Target: "sidebar"})
	settleKeyboard(tt)
	if a.prefs.SidebarHidden {
		t.Fatal("sidebar not revealed")
	}
	themeRun(t, a, "ui.focus", panelExample{Target: "history-search"})
	settleKeyboard(tt)
	if p.info.Focused() {
		t.Fatal("history not revealed")
	}
	themeRun(t, a, "ui.focus", panelExample{Target: "files"})
	settleKeyboard(tt)
	if p.info.Hidden() || p.files.Hidden() {
		t.Fatal("files not revealed")
	}
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	themeRun(t, a, "ui.focus", panelExample{Target: "history"})
	settleKeyboard(tt)
	if a.commandPanel.Open() || a.UIState().Focus.Region != "history" {
		t.Fatal("command panel did not hand off focus")
	}
	installSettingsViewFixture(a)
	settleKeyboard(tt)
	r := a.ExecuteUICommand(a.pageCommandRequest("ui.focus", `{"target":"history-search"}`))
	if r.Status != "rejected" || !a.settings.State.Open() {
		t.Fatal("stole modal focus", r)
	}
	tt.Key(ui.Cmd, ui.Key2)
	settleKeyboard(tt)
	if a.keyboard.Waiting().Key != "" {
		t.Fatal("modal shortcut escaped")
	}
	showSettings(a, false)
	p.installPageState(p.WithPreview(2))
	r = a.ExecuteUICommand(a.pageCommandRequest("ui.focus", `{"target":"content"}`))
	if r.Status != "rejected" {
		t.Fatal("preview falsely focusable")
	}
	p.installPageState(p.WithKind("blame"))
	r = a.ExecuteUICommand(a.pageCommandRequest("ui.focus", `{"target":"history"}`))
	if r.Status != "rejected" {
		t.Fatal("blame reported history target")
	}
	p.installPageState(p.WithKind("history"))

}
func TestKeyboardSidebarCursorIdentityAndCommands(t *testing.T) {
	a, s, _, tt := keyboardFixture(t)
	themeRun(t, a, "ui.focus", panelExample{Target: "sidebar"})
	settleKeyboard(tt)
	tt.Key(0, ui.KeyDown)
	settleKeyboard(tt)
	if s.current().sideReading.Cursor() != 0 || s.current().sidebar.Cursor() != sidebar.RowKey(s.current().sidebarRows.At(0)) {
		t.Fatal("sidebar cursor did not move", s.current().sideReading.Cursor())
	}
	// Activate a group through the same stable command used by keyboard and clicks.
	var key string
	for _, r := range s.current().sidebarRows.All() {
		if r.Header && r.Target == "BRANCHES" {
			key = sidebar.RowKey(r)
		}
	}
	themeRun(t, a, "sidebar.navigate", sidebarInput{Direction: "activate", Target: key})
	settleKeyboard(tt)
	if !s.current().sidebar.Closed("BRANCHES") {
		t.Fatal("Enter group action")
	}
	tt.Key(0, ui.KeyRight)
	settleKeyboard(tt)
	if s.current().sidebar.Closed("BRANCHES") {
		t.Fatal("Right did not open")
	}
	tt.Key(0, ui.KeyLeft)
	settleKeyboard(tt)
	if !s.current().sidebar.Closed("BRANCHES") {
		t.Fatal("Left did not close")
	}
	a.captureSessions()
	if a.prefs.OpenSessions[0].Pages[0].Sidebar.Cursor != key || a.UIState().Repositories[0].SidebarCursorKey != key {
		t.Fatal("cursor not in saved/queryable state")
	}
	s.current().sidebarRows = sidebar.RowsOf([]sideRow{{Kind: "branch", Target: "other"}, {Header: true, Target: "BRANCHES", Group: "BRANCHES"}})
	key = sidebar.RowKey(s.current().sidebarRows.At(1))
	s.current().sidebar = s.current().sidebar.WithCursor(key)
	s.current().sideReading = s.current().sideReading.Showing(s.current().sidebarRows.CursorIndex(s.current().sidebar.Cursor()))
	if s.current().sideReading.Cursor() != 1 {
		t.Fatal("identity not restored after reorder")
	}
	before := s.current().sidebar.Cursor()
	result := a.ExecuteUICommand(a.pageCommandRequest("sidebar.navigate", `{"direction":"activate","target":"missing"}`))
	if result.Status != "rejected" || s.current().sidebar.Cursor() != before {
		t.Fatal("stale target mutated cursor")
	}
}
func TestKeyboardPendingFocusAndInputRestoreWithoutReplay(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("keep draft"))
	previousFocus := a.resume.input.Focus()
	themeRun(t, a, "ui.focus", panelExample{Target: "history-search"})
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if json.Unmarshal(data, &saved) != nil || saved.Focus != previousFocus {
		t.Fatal("unconsumed focus request was checkpointed")
	}
	settleKeyboard(tt)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("draft2")
	data, err = a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	themeRun(t, a, "ui.focus", panelExample{Target: "content"})
	settleKeyboard(tt)
	a.resume.input = workspace.NewInputs(a.resume.input.Positions(), a.resume.input.Focus(), saved.Inputs, saved.Focus)
	settleKeyboard(tt)
	if !tt.Focused("历史搜索") || p.timeline.Draft().Text() != "draft2" || p.timeline.Query().Text != "" || p.primaryJob.Busy {
		t.Fatal("restoration submitted query")
	}
	state := a.UIState()
	if !strings.HasPrefix(state.Focus.Key, "page/") {
		t.Fatal(state.Focus)
	}
	state.Focus.Targets[0].ID = "changed"
	if a.UIState().Focus.Targets[0].ID == "changed" {
		t.Fatal("snapshot aliased runtime")
	}
	// A different page must not receive a deferred transfer intended for this one.
	themeRun(t, a, "ui.focus", panelExample{Target: "history-search"})
	s := a.current()
	s.pages.Append(newPage(p.repo, "other", "history"))
	s.pages.SelectAt(1)
	settleKeyboard(tt)
	if a.keyboard.Waiting().Key != "" {
		t.Fatal("deferred focus leaked across pages")
	}
}

func TestKeyboardEditorFindKeepsPriorityAndPendingIsBounded(t *testing.T) {
	a, _, _, tt := keyboardFixture(t)
	themeRun(t, a, "ui.focus", panelExample{Target: "content"})
	settleKeyboard(tt)
	tt.Key(ui.Cmd, ui.KeyF)
	settleKeyboard(tt)
	if got := a.UIState().Focus.Region; got != "content" {
		t.Fatal("editor find was hijacked by history search", got)
	}
	// A missing current-pass native mount fails and releases the formal request;
	// it cannot remain pending and steal a later component's focus.
	themeRun(t, a, "ui.focus", panelExample{Target: "content"})
	a.beginKeyboardInputs()
	probe := ui.NewTester(func(c *ui.Context) { a.updateKeyboardFocus(c) }, 200, 100)
	probe.Frame()
	if a.keyboard.Waiting().Key != "" || a.UIState().Focus.Error != "该区域当前无法获得焦点" {
		t.Fatal("unmounted native focus was retained")
	}

}

func TestKeyboardSidebarFallbackIdentityMatchesVisibleCursor(t *testing.T) {
	s := &session{}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().sidebar = s.current().sidebar.WithCursor("deleted")
	s.current().sidebarRows = sidebar.RowsOf([]sideRow{{Header: true, Group: "BRANCHES", Target: "BRANCHES"}})
	s.current().sideReading = s.current().sideReading.Showing(s.current().sidebarRows.CursorIndex(s.current().sidebar.Cursor()))
	if s.current().sideReading.Cursor() != 0 || s.current().sidebar.Cursor() != "deleted" {
		t.Fatal("derived fallback wrote requested business selection")
	}
	s.current().sidebarRows = sidebar.RowList{}
	s.current().sideReading = s.current().sideReading.Showing(s.current().sidebarRows.CursorIndex(s.current().sidebar.Cursor()))
	if s.current().sideReading.Cursor() != -1 || s.current().sidebar.Cursor() != "deleted" {
		t.Fatal("empty derived list changed requested selection")
	}
}

func TestKeyboardSidebarButtonEnterAndOtherInputRestoration(t *testing.T) {
	a, s, p, tt := keyboardFixture(t)
	var label string
	for _, r := range s.current().sidebarRows.All() {
		if r.Header && r.Target == "BRANCHES" {
			label = r.DisplayLabel(english.Text(nil))
		}
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if !s.current().sidebar.Closed("BRANCHES") {
		t.Fatal("group did not close")
	}
	// Keep the button focused while its keyboard-list cursor describes another row.
	s.current().sideReading = s.current().sideReading.Showing(0)
	s.current().sidebar = s.current().sidebar.WithCursor(sidebar.RowKey(s.current().sidebarRows.At(0)))
	tt.Key(0, ui.KeyEnter)
	settleKeyboard(tt)
	if s.current().sidebar.Closed("BRANCHES") {
		t.Fatal("ancestor Enter swallowed the focused button")
	}
	hidden := "page/hidden/query"
	a.resume.input = workspace.NewInputs(a.resume.input.Positions(), a.resume.input.Focus(), map[string]inputPosition{hidden: {Anchor: 2, Caret: 5}}, a.resume.input.Restoring())
	themeRun(t, a, "ui.focus", panelExample{Target: "history-search"})
	settleKeyboard(tt)
	tt.Type("edit")
	if pos, ok := a.resume.input.Pending()[hidden]; !ok || pos.Anchor != 2 || pos.Caret != 5 {
		t.Fatal("explicit focus/edit discarded other pages' pending selections")
	}
	a.resume.input = a.resume.input.WithRestoring(pageFocusKey(p, "code"))
	s.pages.Append(newPage(p.repo, "other", "history"))
	a.invokeCommand("page.activate", "test", cmdexec.Address{Page: s.pages.At(1).ID()})
	if a.resume.input.Restoring() != "" {
		t.Fatal("user page switch kept a deferred restore focus")
	}
	if _, ok := a.resume.input.Pending()[hidden]; !ok {
		t.Fatal("page switch discarded other selection restoration")
	}
}

func TestKeyboardRestoreWaitsForCommandPanel(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	openTestPanel(t, a, "commands.open", formExample{Target: "ui.focus"})
	a.resume.input = a.resume.input.WithRestoring(pageFocusKey(p, "query"))
	settleKeyboard(tt)
	if a.resume.input.Restoring() != pageFocusKey(p, "query") || tt.Focused("历史搜索") {
		t.Fatal("restoration entered or was consumed behind command panel")
	}
	a.commandPanel.State = a.commandPanel.WithVisibility(false, a.commandPanel.Session())
	settleKeyboard(tt)
	if !tt.Focused("历史搜索") || a.resume.input.Restoring() != "" {
		t.Fatal("focus did not restore when its region became available")
	}
}

func TestHiddenSidebarReleasesNativeListAndCannotKeepFocus(t *testing.T) {
	a, s, _, tt := keyboardFixture(t)
	themeRun(t, a, "ui.focus", panelExample{Target: "sidebar"})
	settleKeyboard(tt)
	scene := a.sidebarScene(s)
	if a.UIState().Focus.Region != "sidebar" {
		t.Fatal("fixture sidebar not focused")
	}
	before, _ := a.navigationUI.SidebarReading(scene)
	themeRun(t, a, "layout.panel", panelExample{Panel: "sidebar", Visible: cmdexec.Bool(false)})
	settleKeyboard(tt)
	if _, ok := a.navigationUI.SidebarReading(scene); ok || a.UIState().Focus.Region == "sidebar" {
		t.Fatal("hidden sidebar retained native capability/focus")
	}
	if s.current().sideReading.Position() != before.Reading.Position {
		t.Fatal("native release lost accepted reading")
	}
}
