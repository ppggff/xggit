package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"xggit/internal/workspacecodec"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature/settings"
	"xggit/internal/preferences"
	"xggit/internal/workspacesnapshot"
)

func TestPageTabCloseMenuTargetsTheClickedTab(t *testing.T) {
	a, home, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	s := a.current()
	left := newPage(s.repo, "左侧测试页", "todo")
	middle := newPage(s.repo, "中间测试页", "todo")
	right := newPage(s.repo, "右侧测试页", "todo")
	s.pages.Append(left, middle, right)
	s.pages.Select(right)
	tt := ui.NewTester(func(c *ui.Context) { a.pageHeaderView(c, s) }, 1050, 60)
	if err := tt.RightClick("左侧测试页"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("关闭右侧所有标签"); err != nil {
		t.Fatal(err)
	}
	if s.pages.Len() != 2 || s.pages.At(0) != home || s.current() != left {
		t.Fatal("menu followed the active tab instead of the clicked tab", a.error)
	}
	for _, restored := range []*page{middle, right} {
		readRun(t, a, wait, "history.undo", cmdexec.Empty{})
		if s.current().ID() != restored.ID() {
			t.Fatal("bulk close undo did not reopen in original order")
		}
	}
	tt.Frame()
	if got := s.pages.Snapshot(); len(got) != 4 || got[2].ID() != middle.ID() || got[3].ID() != right.ID() {
		t.Fatal("undo changed tab order")
	}
	if err := tt.RightClick("右侧测试页"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("关闭左侧所有标签"); err != nil {
		t.Fatal(err)
	}
	if s.pages.Len() != 2 || s.pages.At(0) != home || s.current().ID() != right.ID() {
		t.Fatal("left close removed a protected tab or the right target")
	}
	readRun(t, a, wait, "page.close", tabExample{Page: home.ID(), Mode: "others"})
	tt.Frame()
	button, ok := tt.AccessByRole(ui.RoleButton, "关闭当前页面")
	if s.pages.Len() != 1 || !ok || !button.Disabled {
		t.Fatal("main history lost its disabled close button", button)
	}
}

func TestWorkingFileTreeKeepsExpandedRowsAcrossPageAndScopeSwitches(t *testing.T) {
	a, home, wait := readingFixture(t)
	s := a.current()
	file := "deep/nested/你好 file.go"
	writeChanges := func(text string) {
		t.Helper()
		write := func(path string) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(home.repo.Path, path), []byte(text), 0600); err != nil {
				t.Fatal(err)
			}
		}
		write(file)
		for i := range 40 {
			write(fmt.Sprintf("deep/nested/zz-scroll-%02d.go", i))
		}
	}
	writeChanges("package staged\n")
	creationGit(t, home.repo.Path, "add", "--", "deep/nested")
	writeChanges("package unstaged\n")
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	work := s.current()
	readRun(t, a, wait, "tree.expand", treeExample{Tree: "files", Mode: "loaded", Expanded: cmdexec.Bool(true)})
	tt := ui.NewTester(a.view, 1100, 700)
	check := func() {
		t.Helper()
		if work.files.Hidden() || !work.files.Opened("deep") || !work.files.Opened("deep/nested") {
			t.Fatalf("working file tree lost its open rows: %+v %v", capturePage(work).OpenDirs, a.error)
		}
	}
	check()
	if !tt.HasText("zz-scroll-00.go") {
		t.Fatal("expanded file tree did not show nested file")
	}
	tree, ok := tt.AccessByRole(ui.RoleTree, "文件列表")
	if !ok {
		t.Fatal("working tree did not expose its viewport")
	}
	tt.Scroll(tree.Bounds.X+15, tree.Bounds.Y+45, 0, 260)
	tt.Frame()
	position, anchor := work.fileTreeViewport()
	if position.Row <= 0 || anchor == "" {
		t.Fatalf("did not move from the top of the working file tree: %+v, %q", position, anchor)
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: home.ID()})
	tt.Frame()
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: work.ID()})
	tt.Frame()
	check()
	if restored, name := work.fileTreeViewport(); restored != position || name != anchor {
		t.Fatalf("working file list did not recover its original viewport: %+v, %q; want %+v, %q", restored, name, position, anchor)
	}
	readRun(t, a, wait, "comparison.configure", compareExample{Scope: "staged"})
	tt.Frame()
	check()
	if err := tt.Click("收起详情"); err != nil {
		t.Fatal(err)
	}
	check()
	if !work.info.Hidden() || tt.HasText("文件工具栏分隔线") {
		t.Fatal("title bar did not leave the working file list on its own")
	}
	if err := tt.Click("显示详情"); err != nil {
		t.Fatal(err)
	}
	if work.info.Hidden() || !tt.HasText("文件工具栏分隔线") {
		t.Fatal("title bar did not restore the working reader")
	}
}

func TestTitlebarDetailsControlsSearchAndTodo(t *testing.T) {
	t.Run("search", func(t *testing.T) {
		a, p, wait := longSearchFixture(t)
		tt := ui.NewTester(a.view, 1100, 700)
		if !tt.HasText("layout-resize/search-results") {
			t.Fatal("search results did not show the context split")
		}
		readRun(t, a, wait, "layout.panel", panelExample{Page: p.ID(), Panel: "details", Visible: cmdexec.Bool(false)})
		tt.Frame()
		if !p.info.Hidden() || tt.HasText("layout-resize/search-results") || !tt.HasText("long.txt") {
			t.Fatal("hiding search details did not keep the search result list")
		}
		if err := tt.Click("显示详情"); err != nil {
			t.Fatal(err)
		}
		if p.info.Hidden() || !tt.HasText("layout-resize/search-results") {
			t.Fatal("title bar did not restore search context split")
		}
	})
	t.Run("todo", func(t *testing.T) {
		a, _, wait := collaborationFixture(t)
		readRun(t, a, wait, "todo.open", cmdexec.Empty{})
		p := a.current().current()
		tt := ui.NewTester(a.view, 1100, 700)
		if err := tt.Click("收起详情"); err != nil {
			t.Fatal(err)
		}
		if !p.info.Hidden() || tt.HasText("layout-resize/todo") {
			t.Fatal("title bar did not hide Todo details")
		}
		collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "new"})
		tt.Frame()
		button, ok := tt.AccessByRole(ui.RoleButton, "收起详情")
		if p.info.Hidden() || !tt.HasText("layout-resize/todo") || !ok || !button.Disabled {
			t.Fatal("starting a Todo draft did not reveal its details and prevent hiding the editor", button)
		}
	})
}

func TestListHoverSettingsHaveIndependentDraftAndSavedValues(t *testing.T) {
	a, _, _ := operationFixture(t)
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	auxiliaryRun(t, a, "settings.edit", settingExample{Category: "list-hover"})
	fields := make([]cmdexec.FormField, 0, len(preferences.ListHovers))
	for _, option := range preferences.ListHovers {
		fields = append(fields, cmdexec.FormField{Name: option.Field, Value: "false"})
	}
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: fields})
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "filesRowHover", Value: "true"}}})
	bad := submitSettings(a, settings.Edit{Fields: []settings.Field{{Name: "filesRowHover", Value: "invalid"}}})
	if bad.Status != "rejected" || len(a.UIState().Layout.ListHoverDisabled) != 0 || len(settingsForm(a).ListHoverDisabled) != len(fields)-1 {
		t.Fatal("invalid edit or draft changed applied settings", bad)
	}
	if got := workspacecodec.DecodeReadingPreferences(workspacecodec.EncodeReadingPreferences(a.settings.State.Form())); !slices.Equal(got.ListHoverDisabled, settingsForm(a).ListHoverDisabled) {
		t.Fatal("workspace draft lost per-list hover choices")
	}
	auxiliaryRun(t, a, "settings.apply", cmdexec.Empty{})
	restarted := &App{}
	restarted.load()
	if restarted.prefs.NoListHover("files") || !restarted.prefs.NoListHover("history") || !slices.Equal(a.UIState().Layout.ListHoverDisabled, restarted.UIState().Layout.ListHoverDisabled) {
		t.Fatal("per-list settings did not survive restart")
	}
	draft := restarted.prefs.Values().Form()
	for _, option := range preferences.ListHovers {
		draft.ListHoverDisabled = preferences.WithListHover(draft.ListHoverDisabled, option.List, true)
	}
	wire, err := json.Marshal(workspacecodec.EncodeReadingPreferences(draft))
	if err != nil {
		t.Fatal(err)
	}
	var saved workspacesnapshot.AppReadingPrefs
	if err := json.Unmarshal(wire, &saved); err != nil {
		t.Fatal(err)
	}
	decoded := workspacecodec.DecodeReadingPreferences(saved)
	if decoded.ListHoverDisabled == nil || len(decoded.ListHoverDisabled) != 0 || len(restarted.prefs.Values().With(decoded).ListHoverDisabled) != 0 {
		t.Fatal("explicitly enabling all lists in the draft was lost after JSON round trip")
	}
}
