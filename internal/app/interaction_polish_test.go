package app

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/files"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestSidebarFoldButtonTogglesFromActualExpansion(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	sidebarRun(t, a, "tree.expand", sidebarInput{Tree: "sidebar", Expanded: cmdexec.Bool(true)})
	tt := ui.NewTester(func(c *ui.Context) { a.sidebar(c, s) }, 260, 600)
	if err := tt.Click("折叠侧栏分组"); err != nil {
		t.Fatal(err)
	}
	rows, view := a.sidebarRowsSnapshot(s)
	if !sidebar.AllCollapsed(rows, view) {
		t.Fatal("not collapsed")
	}
	if err := tt.Click("展开侧栏分组"); err != nil {
		t.Fatal(err)
	}
	rows, view = a.sidebarRowsSnapshot(s)
	if sidebar.AllCollapsed(rows, view) {
		t.Fatal("did not expand")
	}
}
func TestFileFoldToggleExpandsCompleteCachedTreeWithoutChangingSearchScope(t *testing.T) {
	p := directoryFixture()
	next := p.files.Directory()
	next = next.WithAll([]gitread.File{{Path: "top", Mode: "100644"}, {Path: "src/nested/one.go", Mode: "100644"}, {Path: "other/two.go", Mode: "100644"}})
	p.files = p.files.WithDirectory(next, p.Mode() == 1)
	p.installPageState(p.WithPath("top"))
	p.info = p.info.WithNotice("preview")
	p.closeFolders()
	a := &App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
	a.invokeCommand("tree.expand", "button", treeExample{Page: p.ID(), Tree: "files", Expanded: cmdexec.Bool(!p.files.Reading().Expand && p.files.AllCollapsed())})
	if !p.files.Opened("src/nested") || !p.files.Opened("other") {
		t.Fatal("expand-all missed initially unloaded folder")
	}
	if p.files.Options().Whole() || p.files.Options().Flat() || p.CurrentPath() != "top" || p.info.Notice() != "preview" {
		t.Fatal("expanding changed reading intent")
	}
	if _, oldChanged := next.Folders()["src/nested"]; oldChanged {
		t.Fatal("cached snapshot mutated")
	}
	a.invokeCommand("tree.expand", "button", treeExample{Page: p.ID(), Tree: "files", Expanded: cmdexec.Bool(!p.files.Reading().Expand && p.files.AllCollapsed())})
	if !p.files.AllCollapsed() {
		t.Fatal("second click did not collapse")
	}
	a.invokeCommand("tree.expand", "button", treeExample{Page: p.ID(), Tree: "files", Expanded: cmdexec.Bool(!p.files.Reading().Expand && p.files.AllCollapsed())})
	if p.files.AllCollapsed() {
		t.Fatal("third click did not expand")
	}
}
func TestCollapseCancelsPendingExpandAll(t *testing.T) {
	p := directoryFixture()
	p.editFilesReading(func(r *files.Reading) { r.Expand = true })
	p.editFilesReading(func(r *files.Reading) { r.Folder = "*" })
	canceled := false
	p.treeJob = cmdexec.Slot{Busy: true, Cancel: func() { canceled = true }}
	(&App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}).invokeCommand("tree.expand", "button", treeExample{Page: p.ID(), Tree: "files", Expanded: cmdexec.Bool(false)})
	if !canceled || p.files.Reading().Expand || p.treeJob.Busy || p.files.Reading().Folder != "" {
		t.Fatal("pending expand-all was restarted instead of canceled")
	}
}
