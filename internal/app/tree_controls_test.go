package app

import (
	"image/color"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/feature/files"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestSidebarBulkCollapseIncludesNestedFoldersAndWorksDuringFilter(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	s.refs = append(s.refs, gitread.Ref{Name: "refs/heads/topic/nested/one", Kind: "branch"})
	for _, filter := range []string{"", "one"} {
		s.current().sidebar = s.current().sidebar.WithFilter(filter)
		sidebarRun(t, a, "tree.expand", sidebarInput{Tree: "sidebar", Expanded: cmdexec.Bool(true)})
		rows := a.sideRows(s)
		nested := false
		for _, r := range rows {
			if r.Target == "refs/heads/topic/nested/one" {
				nested = true
			}
		}
		if !nested {
			t.Fatal("bulk expand did not expose nested ref", filter, rows)
		}
		sidebarRun(t, a, "tree.expand", sidebarInput{Tree: "sidebar", Expanded: cmdexec.Bool(false)})
		for _, r := range a.sideRows(s) {
			if r.Kind == "branch" || r.Folder {
				t.Fatal("child survived collapse", filter, r)
			}
		}
		sidebarRun(t, a, "tree.expand", sidebarInput{Tree: "sidebar", Expanded: cmdexec.Bool(true)})
		if s.current().sidebar.Closed("BRANCHES") {
			t.Fatal("group did not reopen", filter)
		}
	}
}
func TestWholeTreeSearchPreservesTreeAndFlatChoice(t *testing.T) {
	for _, flat := range []bool{false, true} {
		p := directoryFixture()
		p.files = p.files.WithOptions(filelist.LayoutChange(flat, false).Apply(p.files.Options()))
		p.files = p.files.WithOptions(p.files.Options().WithFilter("match"))
		d := p.files.Directory()
		d = d.WithAll([]gitread.File{{Path: "src/nested/match.go", Mode: "100644"}, {Path: "other/no.go", Mode: "100644"}})
		p.files = p.files.WithDirectory(d, p.Mode() == 1)
		a := &App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
		r := a.ExecuteUICommand(a.pageCommandRequest("files.scope", `{"scope":"all"}`))
		if r.Status != "completed" {
			t.Fatal(r)
		}
		if !p.files.Options().Whole() || p.files.Options().Flat() != flat {
			t.Fatal("search changed layout", flat, p.files.Options().Flat())
		}
		if flat {
			if !reflect.DeepEqual(p.files.Tree().Roots(), []string{"src/nested/match.go"}) {
				t.Fatal(p.files.Tree().Roots())
			}
		} else {
			if !p.files.HasFolders() || !p.files.Opened(p.files.Tree().Roots()[0]) {
				t.Fatal("result lost directory hierarchy", p.files.Tree().Roots())
			}
		}
	}
}
func TestFilteringRestoresExpansionAndNeverLoadsUnqueriedDirectories(t *testing.T) {
	p := directoryFixture()
	next := p.files.Directory()
	next = next.WithFolder("src", []gitread.File{{Path: "src/one.go", Mode: "100644"}})
	p.files = p.files.WithDirectory(next, p.Mode() == 1)
	p.closeFolders()
	p.files = p.files.WithOptions(p.files.Options().WithFilter("one"))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	if !p.files.Opened("src") || p.files.Opened("other") {
		t.Fatal("filter opened unrelated unloaded folder")
	}
	(&App{sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}).maintainDirectoryReads()
	if p.treeJob.Busy {
		t.Fatal("local filter started directory reads")
	}
	p.files = p.files.WithOptions(p.files.Options().WithFilter(""))
	p.files = p.files.Arranged(p.Mode() == 1, true)
	if p.files.Opened("src") {
		t.Fatal("clearing filter lost original collapse state")
	}
}
func TestFileCollapseKeepsContentAndRestoresWithoutRevealingFile(t *testing.T) {
	p := directoryFixture()
	p.installPageState(p.WithPath("src/one.go"))
	p.files = p.files.Opening("src")
	p.files = p.files.Opening("src/nested")
	p.info = p.info.WithNotice("visible content")
	p.files = p.files.WithHidden(true)
	p.info = p.info.WithHidden(true)
	canceled := false
	p.treeJob = cmdexec.Slot{Busy: true, Cancel: func() { canceled = true }}
	p.editFilesReading(func(r *files.Reading) { r.Folder = "src" })
	a := &App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
	if r := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","expanded":false}`)); r.Status != "completed" {
		t.Fatal(r)
	}
	if !canceled || p.files.Opened("src") || p.info.Notice() != "visible content" {
		t.Fatal("collapse changed content or kept query")
	}
	saved := capturePage(p)
	q := newPage(p.repo, "history", "history")
	applyPageInputs(q, saved)
	setFileIdentity(q, gitread.File{Path: "src/one.go"})
	if !q.files.Hidden() || !q.info.Hidden() || !q.files.Collapsed() || q.files.Opened("src") {
		t.Fatal("collapsed state was not restored")
	}
}
func TestPanelControlsCanAlwaysRestoreTheirContent(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := navFixture()
	a.colors = colors.New("macos-light", nil)
	p := a.current().current()
	p.installPageState(p.WithCommit(gitread.Commit{OID: "one", Message: "subject"}))
	p.info = p.info.WithNotice("detail body")
	tt := ui.NewTester(a.view, 1100, 700)
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatal(err)
	}
	if !a.prefs.SidebarHidden || tt.HasText("侧边栏过滤") {
		t.Fatal("sidebar stayed visible")
	}
	if err := tt.Click("显示侧栏"); err != nil {
		t.Fatal(err)
	}
	if a.prefs.SidebarHidden || !tt.HasText("侧边栏过滤") {
		t.Fatal("sidebar could not restore")
	}
	if err := tt.Click("收起详情"); err != nil {
		t.Fatal(err)
	}
	if !p.info.Hidden() || tt.HasText("detail body") {
		t.Fatal("detail stayed visible")
	}
	if err := tt.Click("显示详情"); err != nil {
		t.Fatal(err)
	}
	if p.info.Hidden() || !tt.HasText("detail body") {
		t.Fatal("detail could not restore")
	}
}
func TestPendingFirstTreeSwitchKeepsRequestedSegmentAndPreviousContent(t *testing.T) {
	a := navFixture()
	s := a.current()
	p := s.current()
	p.installPageState(p.WithCommit(gitread.Commit{OID: "one", Message: "subject"}))
	p.info = p.info.WithNotice("previous file remains visible")
	rememberDetail(p)
	p.installPageState(p.WithMode(1))
	p.detailJob.Busy = true
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("")); a.detailView(c, s, p) }, 900, 500)
	if !tt.HasText("previous file remains visible") || p.detail.shown.Mode() != 0 {
		t.Fatal("pending read discarded consistent old content")
	}
	faceBrightness := func(label string) int {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatal(label)
		}
		colors := map[color.RGBA]int{}
		for y := int(r.Y) + 3; y < int(r.Y+r.H)-3; y++ {
			for x := int(r.X) + 3; x < int(r.X+r.W)-3; x++ {
				colors[tt.Image().RGBAAt(x, y)]++
			}
		}
		var face color.RGBA
		count := 0
		for col, n := range colors {
			if n > count {
				face, count = col, n
			}
		}
		return int(face.R) + int(face.G) + int(face.B)
	}
	if faceBrightness("文件树") <= faceBrightness("变更")+10 {
		t.Fatal("pending read reverted selected mode to Changes")
	}
}

func TestFilteredCollapseSurvivesModelRefreshAndMenuCanExpand(t *testing.T) {
	p := directoryFixture()
	d := p.files.Directory()
	d = d.WithAll([]gitread.File{{Path: "src/deep/one.go", Mode: "100644"}})
	p.files = p.files.WithOptions(p.files.Options().WithFilter("one"))
	p.files = p.files.WithOptions(p.files.Options().WithWhole(true))
	p.files = p.files.WithDirectory(d, p.Mode() == 1)
	a := &App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
	if r := a.ExecuteUICommand(a.pageCommandRequest("tree.expand", `{"tree":"files","expanded":false}`)); r.Status != "completed" {
		t.Fatal(r)
	}
	p.files = p.files.WithDirectory(d, p.Mode() == 1)
	for dir := range p.files.OpenFolders() {
		t.Fatal("refresh reopened collapsed result", dir)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 300, 400)
	if err := tt.Click("排列"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("展开已加载目录"); err != nil {
		t.Fatal(err)
	}
	if p.files.Collapsed() || !p.files.Opened(p.files.Tree().Roots()[0]) {
		t.Fatal("menu did not expand results")
	}
	if err := tt.Click("排列"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("收起文件栏"); err != nil {
		t.Fatal(err)
	}
	if !p.files.Hidden() {
		t.Fatal("menu did not hide file pane")
	}
}
