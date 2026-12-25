package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestShellOpenMenuUsesCurrentRegisteredRepositories(t *testing.T) {
	a, _, ref, _ := catalogActivationFixture(t)
	catalogRun(t, a, "catalog.close", map[string]any{"repository": ref.SourceID})
	q := fileSelectionQueue(a)
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 1100) }, 1100, 100)
	settleKeyboard(tt)
	openMenu := func() []string {
		t.Helper()
		if err := tt.Click("打开"); err != nil {
			t.Fatal(err)
		}
		return tt.Menu()
	}
	name := catalogName(a.catalog.store.Snapshot().Entries[ref.EntryID])
	if menu := openMenu(); !slices.Equal(menu, []string{"新增…", name}) {
		t.Fatal(menu)
	}
	newName := "Renamed repository"
	if err := a.catalogUpdate(func(c *repocatalog.Catalog) error {
		_, err := c.Manage(ref.SourceID, &newName, nil, nil, "", nil)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	roots := len(a.commands.order)
	if err := tt.ChooseMenuItem(name); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != roots || a.sessions.Len() != 0 {
		t.Fatal("stale menu opened a repository")
	}
	if menu := openMenu(); !slices.Equal(menu, []string{"新增…", newName}) {
		t.Fatal(menu)
	}
	if err := tt.ChooseMenuItem(newName); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != roots+1 {
		t.Fatal("menu did not submit exactly one command")
	}
	id := a.commands.order[len(a.commands.order)-1]
	initial, _ := a.UICommandResult(id)
	result := waitReadLifecycle(t, a, q, initial)
	if result.CommandID != "catalog.activate" || result.Status != "completed" || a.sessions.Len() != 1 || !primaryPageReady(a.current().current()) {
		t.Fatal("registered repository did not open through the catalog", result)
	}
	settleKeyboard(tt)
	if menu := openMenu(); !slices.Equal(menu, []string{"新增…", newName}) {
		t.Fatal(menu)
	}
	if err := tt.ChooseMenuItem("新增…"); err != nil {
		t.Fatal(err)
	}
	if !a.browse.Report(a.browseHost()).Open {
		t.Fatal("new did not open the repository browser")
	}
}

func TestShellSidebarNativeSaveFailureKeepsPreferenceAndFinalWindowFit(t *testing.T) {
	a, _, _ := operationFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { a.shellView(c) }, 1000, 600)
	settleKeyboard(tt)
	divider, ok := tt.Find("Divider")
	if !ok {
		t.Fatal("missing actual root split")
	}
	x, y := divider.X+divider.W/2, divider.Y+divider.H/2
	tt.Press(x, y)
	tt.Move(x+30, y)
	tt.Release(x+30, y)
	settleKeyboard(tt)
	before := a.prefs.Sidebar
	roots := len(a.commands.order)
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XGGIT_STATE_DIR", blocked)
	tt.Key(0, ui.KeyRight)
	settleKeyboard(tt)
	r := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if len(a.commands.order) != roots+1 || r.CommandID != "layout.resize" || r.Status != "failed" || len(r.Receipts) != 0 || a.prefs.Sidebar != before {
		t.Fatal("failed native save changed applied preference", r.Status, r.Error, a.error)
	}
	roots = len(a.commands.order)
	tt.SetSize(500, 420)
	settleKeyboard(tt)
	if len(a.commands.order) != roots || a.prefs.Sidebar != before {
		t.Fatal("windowfit saved new preference")
	}
}

func TestShellExportNoticeCloseUsesActualFactAndRejectsOldPress(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.exports.State = a.exports.State.Saved("/accepted-first.patch")
	tt := ui.NewTester(func(c *ui.Context) { a.shellView(c) }, 1000, 600)
	if err := tt.Click("关闭导出提示"); err != nil {
		t.Fatal(err)
	}
	r := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if r.CommandID != "panel.close" || r.Status != "completed" || a.exports.State.Path() != "" || len(r.Receipts) == 0 {
		t.Fatal("notice close lacked actual effect", r.Status, r.Error)
	}
	a.exports.State = a.exports.State.Saved("/accepted-second.patch")
	tt.Frame()
	button, ok := tt.Find("关闭导出提示")
	if !ok {
		t.Fatal("missing actual notice close")
	}
	x, y := button.X+button.W/2, button.Y+button.H/2
	tt.Press(x, y)
	a.exports.State = a.exports.State.Saved("/accepted-replacement.patch")
	tt.Frame()
	roots := len(a.commands.order)
	tt.Release(x, y)
	if a.exports.State.Path() != "/accepted-replacement.patch" || len(a.commands.order) != roots {
		t.Fatal("old press closed replacement result", a.error)
	}
}

func TestShellNativeRepoPressCannotAcquireRebuiltSameIdentity(t *testing.T) {
	a, _, _ := operationFixture(t)
	r := &gitread.Repo{Path: "/second", Common: "/second/.git"}
	second := &session{repo: r, pages: workspacenav.Of(newPage(r, "history", "history")), commandEpoch: historyCommandIdentity.Add(1)}
	a.sessions.Append(second)
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 1100) }, 1100, 100)
	settleKeyboard(tt)
	tab, ok := tt.Find("second")
	if !ok {
		t.Fatal("missing actual repo tab")
	}
	x, y := tab.X+tab.W/2, tab.Y+tab.H/2
	tt.Press(x, y)
	// The same stable repository identity is a new runtime session; no old
	// native gesture may adopt it. Keep the original foreground throughout.
	replacement := &session{repo: r, pages: workspacenav.Of(newPage(r, "history", "history")), commandEpoch: historyCommandIdentity.Add(1)}
	a.sessions.Replace(1, replacement)
	roots := len(a.commands.order)
	tt.Frame()
	tt.Release(x, y)
	if a.current() == replacement || len(a.commands.order) != roots {
		t.Fatal("old repo gesture acquired replacement", a.error)
	}
}

func TestShellFrozenRepositoryMenusRejectDifferentOwner(t *testing.T) {
	for _, menu := range []bool{false, true} {
		t.Run(map[bool]string{false: "close", true: "switch"}[menu], func(t *testing.T) {
			a, first, _ := operationFixture(t)
			r := &gitread.Repo{Path: "/second", Common: "/second/.git"}
			second := &session{repo: r, pages: workspacenav.Of(newPage(r, "history", "history")), commandEpoch: historyCommandIdentity.Add(1)}
			a.sessions.Append(second)
			width := 1100
			if menu {
				width = 500
				r.Path = "/second-with-a-long-repository-description"
				r.Common = r.Path + "/.git"
			}
			tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, float32(width)) }, width, 100)
			if menu {
				if err := tt.Click(repoName(first)); err != nil {
					t.Fatal(err)
				}
				if len(tt.Menu()) != 2 {
					t.Fatal("missing compact repo menu")
				}
			} else {
				if err := tt.RightClick(repoName(first)); err != nil {
					t.Fatal(err)
				}
				if len(tt.Menu()) != 1 {
					t.Fatal("missing repo close menu")
				}
			}
			result := a.ExecuteUICommand(a.pageExportRequest("repo.activate", cmdexec.Args{Repository: a.repositoryCommandKey(second)}))
			if result.Status != "completed" {
				t.Fatal(result.Status, result.Error)
			}
			tt.Frame()
			roots := len(a.commands.order)
			if menu {
				if err := tt.ChooseMenuItem(repoName(first)); err != nil {
					t.Fatal(err)
				}
			} else if err := tt.ChooseMenuItem("关闭当前仓库"); err != nil {
				t.Fatal(err)
			}
			if a.current() != second || a.sessions.Len() != 2 || len(a.commands.order) != roots {
				t.Fatal("old title control affected different owner", a.error)
			}
		})
	}
}
