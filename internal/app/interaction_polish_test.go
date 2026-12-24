package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestSidebarFoldButtonTogglesFromActualExpansion(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	s.current().hidden = map[string]bool{}
	sidebarRun(t, a, "tree.expand", cmdexec.Args{Tree: "sidebar", Expanded: cmdexec.Bool(true)})
	tt := ui.NewTester(func(c *ui.Context) { a.sidebar(c, s) }, 260, 600)
	if err := tt.Click("折叠侧栏分组"); err != nil {
		t.Fatal(err)
	}
	rows, view := a.sidebarRowsSnapshot(s)
	if !sidebarAllCollapsed(rows, view) {
		t.Fatal("not collapsed")
	}
	if err := tt.Click("展开侧栏分组"); err != nil {
		t.Fatal(err)
	}
	rows, view = a.sidebarRowsSnapshot(s)
	if sidebarAllCollapsed(rows, view) {
		t.Fatal("did not expand")
	}
}
func TestFileFoldToggleExpandsCompleteCachedTreeWithoutChangingSearchScope(t *testing.T) {
	p := directoryFixture()
	next := p.directory.copy()
	next.fullLoaded = true
	next.full = []gitread.File{{Path: "top", Mode: "100644"}, {Path: "src/nested/one.go", Mode: "100644"}, {Path: "other/two.go", Mode: "100644"}}
	p.publishDirectory(next)
	p.currentPath = "top"
	p.message = "preview"
	p.openDirs.Clear()
	a := &App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
	a.invokeCommand("tree.expand", "button", cmdexec.Args{Page: p.id, Tree: "files", Expanded: cmdexec.Bool(!p.expandAllPending && fileTreeAllCollapsed(p))})
	if !p.openDirs.Has("src/nested") || !p.openDirs.Has("other") {
		t.Fatal("expand-all missed initially unloaded folder")
	}
	if p.fileOptions.Whole() || p.fileOptions.Flat() || p.currentPath != "top" || p.message != "preview" {
		t.Fatal("expanding changed reading intent")
	}
	if _, oldChanged := next.dirs["src/nested"]; oldChanged {
		t.Fatal("cached snapshot mutated")
	}
	a.invokeCommand("tree.expand", "button", cmdexec.Args{Page: p.id, Tree: "files", Expanded: cmdexec.Bool(!p.expandAllPending && fileTreeAllCollapsed(p))})
	if !fileTreeAllCollapsed(p) {
		t.Fatal("second click did not collapse")
	}
	a.invokeCommand("tree.expand", "button", cmdexec.Args{Page: p.id, Tree: "files", Expanded: cmdexec.Bool(!p.expandAllPending && fileTreeAllCollapsed(p))})
	if fileTreeAllCollapsed(p) {
		t.Fatal("third click did not expand")
	}
}
func TestCollapseCancelsPendingExpandAll(t *testing.T) {
	p := directoryFixture()
	p.expandAllPending = true
	p.directoryLoading = "*"
	canceled := false
	p.treeJob = cmdexec.Slot{Busy: true, Cancel: func() { canceled = true }}
	(&App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}).invokeCommand("tree.expand", "button", cmdexec.Args{Page: p.id, Tree: "files", Expanded: cmdexec.Bool(false)})
	if !canceled || p.expandAllPending || p.treeJob.Busy || p.directoryLoading != "" {
		t.Fatal("pending expand-all was restarted instead of canceled")
	}
}
