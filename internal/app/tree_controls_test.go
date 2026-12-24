package app

import (
	"github.com/egoist/mygo/ui"
	"image/color"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestSidebarBulkCollapseIncludesNestedFoldersAndWorksDuringFilter(t *testing.T) {
	a := sidebarFixture(t)
	s := a.current()
	s.current().hidden = map[string]bool{}
	s.refs = append(s.refs, gitread.Ref{Name: "refs/heads/topic/nested/one", Kind: "branch"})
	for _, filter := range []string{"", "one"} {
		s.current().sidebar = s.current().sidebar.WithFilter(filter)
		sidebarRun(t, a, "tree.expand", cmdexec.Args{Tree: "sidebar", Expanded: cmdexec.Bool(true)})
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
		sidebarRun(t, a, "tree.expand", cmdexec.Args{Tree: "sidebar", Expanded: cmdexec.Bool(false)})
		for _, r := range a.sideRows(s) {
			if r.Kind == "branch" || r.Folder {
				t.Fatal("child survived collapse", filter, r)
			}
		}
		sidebarRun(t, a, "tree.expand", cmdexec.Args{Tree: "sidebar", Expanded: cmdexec.Bool(true)})
		if sidebarClosed(s, "BRANCHES") {
			t.Fatal("group did not reopen", filter)
		}
	}
}
func TestWholeTreeSearchPreservesTreeAndFlatChoice(t *testing.T) {
	for _, flat := range []bool{false, true} {
		p := directoryFixture()
		p.fileOptions = filelist.LayoutChange(flat, false).Apply(p.fileOptions)
		p.fileOptions = p.fileOptions.WithFilter("match")
		d := p.directory.copy()
		d.fullLoaded = true
		d.full = []gitread.File{{Path: "src/nested/match.go", Mode: "100644"}, {Path: "other/no.go", Mode: "100644"}}
		p.publishDirectory(d)
		a := &App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
		r := a.ExecuteUICommand(a.pageCommandRequest("files.scope", `{"scope":"all"}`))
		if r.Status != "completed" {
			t.Fatal(r)
		}
		if !p.fileOptions.Whole() || p.fileOptions.Flat() != flat {
			t.Fatal("search changed layout", flat, p.fileOptions.Flat())
		}
		if flat {
			if !reflect.DeepEqual(p.roots, []string{"src/nested/match.go"}) {
				t.Fatal(p.roots)
			}
		} else {
			if p.children[p.roots[0]] == nil || !p.openDirs.Has(p.roots[0]) {
				t.Fatal("result lost directory hierarchy", p.roots, p.children)
			}
		}
	}
}
func TestFilteringRestoresExpansionAndNeverLoadsUnqueriedDirectories(t *testing.T) {
	p := directoryFixture()
	next := p.directory.copy()
	next.dirs["src"] = []gitread.File{{Path: "src/one.go", Mode: "100644"}}
	p.publishDirectory(next)
	p.openDirs.Clear()
	p.fileOptions = p.fileOptions.WithFilter("one")
	p.buildTree()
	if !p.openDirs.Has("src") || p.openDirs.Has("other") {
		t.Fatal("filter opened unrelated unloaded folder")
	}
	(&App{sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}).maintainDirectoryReads()
	if p.treeJob.Busy {
		t.Fatal("local filter started directory reads")
	}
	p.fileOptions = p.fileOptions.WithFilter("")
	p.buildTree()
	if p.openDirs.Has("src") {
		t.Fatal("clearing filter lost original collapse state")
	}
}
func TestFileCollapseKeepsContentAndRestoresWithoutRevealingFile(t *testing.T) {
	p := directoryFixture()
	p.currentPath = "src/one.go"
	p.openDirs.Add("src")
	p.openDirs.Add("src/nested")
	p.message = "visible content"
	p.filesHidden = true
	p.detailsHidden = true
	canceled := false
	p.treeJob = cmdexec.Slot{Busy: true, Cancel: func() { canceled = true }}
	p.directoryLoading = "src"
	collapseFileTree(p)
	if !canceled || p.openDirs.Has("src") || p.message != "visible content" {
		t.Fatal("collapse changed content or kept query")
	}
	saved := capturePage(p)
	q := newPage(p.repo, "history", "history")
	applyPageInputs(q, saved)
	setFileIdentity(q, gitread.File{Path: "src/one.go"})
	if !q.filesHidden || !q.detailsHidden || !q.treeCollapsed || q.openDirs.Has("src") {
		t.Fatal("collapsed state was not restored")
	}
}
func TestPanelControlsCanAlwaysRestoreTheirContent(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := navFixture()
	a.theme = appTheme("macos-light")
	p := a.current().current()
	p.commit = gitread.Commit{OID: "one", Message: "subject"}
	p.message = "detail body"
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
	if !p.detailsHidden || tt.HasText("detail body") {
		t.Fatal("detail stayed visible")
	}
	if err := tt.Click("显示详情"); err != nil {
		t.Fatal(err)
	}
	if p.detailsHidden || !tt.HasText("detail body") {
		t.Fatal("detail could not restore")
	}
}
func TestNewNeutralThemesOnlyAccentSmallControls(t *testing.T) {
	for _, pair := range [][2]string{{"macos-light", "accent-light"}, {"macos-dark", "accent-dark"}} {
		neutral, accent := appTheme(pair[0]), appTheme(pair[1])
		if neutral.Background != accent.Background || neutral.Surface != accent.Surface {
			t.Fatal("accent theme tinted large surfaces")
		}
		if !accentWidgets(accent) || accentWidgets(neutral) {
			t.Fatal("wrong widget treatment")
		}
		for _, role := range []string{"input", "select", "action"} {
			if ratio := colorContrast(widgetAccent(accent, role), accent.Surface); ratio < 3 {
				t.Fatalf("widget border contrast %.2f", ratio)
			}
		}
	}
}

func TestPendingFirstTreeSwitchKeepsRequestedSegmentAndPreviousContent(t *testing.T) {
	a := navFixture()
	s := a.current()
	p := s.current()
	p.commit = gitread.Commit{OID: "one", Message: "subject"}
	p.message = "previous file remains visible"
	rememberDetail(p)
	p.mode = 1
	p.detailJob.Busy = true
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(appTheme("")); a.detailView(c, s, p) }, 900, 500)
	if !tt.HasText("previous file remains visible") || p.detail.shown.mode != 0 {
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
	d := p.directory.copy()
	d.fullLoaded = true
	d.full = []gitread.File{{Path: "src/deep/one.go", Mode: "100644"}}
	p.fileOptions = p.fileOptions.WithFilter("one")
	p.fileOptions = p.fileOptions.WithWhole(true)
	p.publishDirectory(d)
	collapseFileTree(p)
	p.publishDirectory(d)
	for dir := range p.openDirs.All() {
		t.Fatal("refresh reopened collapsed result", dir)
	}
	a := &App{prefs: defaults(), sessions: workspacenav.Of(&session{repo: p.repo, pages: workspacenav.Of(p)})}
	tt := ui.NewTester(func(c *ui.Context) { a.filesView(c, p) }, 300, 400)
	if err := tt.Click("排列"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("展开已加载目录"); err != nil {
		t.Fatal(err)
	}
	if p.treeCollapsed || !p.openDirs.Has(p.roots[0]) {
		t.Fatal("menu did not expand results")
	}
	if err := tt.Click("排列"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("收起文件栏"); err != nil {
		t.Fatal(err)
	}
	if !p.filesHidden {
		t.Fatal("menu did not hide file pane")
	}
}
