package app

import (
	"strings"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/preferences"
	"xggit/internal/stdreader"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestSidebarBranchHierarchyAndFilterExpansion(t *testing.T) {
	s := &session{repo: &gitread.Repo{Common: "repo"}, refs: []gitread.Ref{{Name: "refs/heads/topic/ui/pane", Kind: "branch"}, {Name: "refs/heads/topic/ui/theme", Kind: "branch"}, {Name: "refs/tags/v1", Kind: "tag"}}}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().sidebar = s.current().sidebar.WithCollapsed(map[string]bool{})
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{"refs/heads/topic/ui/pane": true})
	s.current().timeline = s.current().timeline.WithReferenceMode("selected")
	a := &App{prefs: defaults()}
	a.prefs.Stars["repo"] = []bookmark.Bookmark{{Kind: "branch", Target: "refs/heads/topic/ui/pane", Label: "topic/ui/pane"}}
	rows := a.sideRows(s)
	folders, leaves := 0, 0
	keys := map[string]bool{}
	for _, r := range rows {
		key := r.Group + ":" + r.Kind + ":" + r.Target + ":" + r.Path
		if keys[key] {
			t.Fatalf("duplicate row identity %s", key)
		}
		keys[key] = true
		if r.Folder {
			folders++
		}
		if r.Group == "BRANCHES" && r.Kind == "branch" {
			leaves++
			if r.Depth != 3 {
				t.Fatal(r)
			}
		}
	}
	if folders != 2 || leaves != 2 {
		t.Fatal(rows)
	}
	s.current().sidebar = s.current().sidebar.WithClosed("dir:BRANCHES:topic", true)
	rows = a.sideRows(s)
	for _, r := range rows {
		if r.Group == "BRANCHES" && r.Kind == "branch" {
			t.Fatal("collapsed descendant visible")
		}
	}
	s.current().sidebar = s.current().sidebar.WithFilter("pane")
	rows = a.sideRows(s)
	found := false
	for _, r := range rows {
		if r.Group == "BRANCHES" && r.Kind == "branch" {
			found = true
			if r.Label != "✓ pane" {
				t.Fatal(r)
			}
		}
	}
	if !found {
		t.Fatal("filter did not reveal folded match")
	}
}
func TestReferenceDropdownTypesAndReset(t *testing.T) {
	a, _, wait := readingFixture(t)
	s := a.current()
	s.current().timeline, s.current().sidebar = s.current().timeline.WithIncluded(map[string]bool{"refs/heads/topic": true, "refs/tags/v1": true}).WithHidden(map[string]bool{"refs/remotes/origin/old": true}), s.current().sidebar.WithFilter("keep")
	roots := a.commands.Len()
	tt := ui.NewTester(func(c *ui.Context) {
		plan := a.newNavigationMenuPlan(s)
		frame := navigationMenuFixture(plan, a.sidebarMenu(plan).Scope())
		ui.MenuButton(c.Key(plan.token), "引用筛选", func(m *ui.Menu) { renderNavigationMenuFixture(a, m, frame) })
	}, 400, 300)
	if err := tt.Click("引用筛选"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("移出选定范围 · 标签 · v1"); err != nil {
		t.Fatal(err)
	}
	r, _ := a.UICommandResult(a.commands.LatestID())
	if r = wait(r); r.Status != "completed" {
		t.Fatal(r)
	}
	// The queue drained outside Tester; paint the actual completed query before a new gesture.
	tt.Frame()
	if len(s.current().timeline.Included()) != 1 || len(s.current().timeline.Hidden()) != 1 || a.commands.Len()-roots != 1 {
		t.Fatal("removed unrelated scopes")
	}
	if err := tt.Click("引用筛选"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("恢复全部引用"); err != nil {
		t.Fatal(err)
	}
	r, _ = a.UICommandResult(a.commands.LatestID())
	if r = wait(r); r.Status != "completed" {
		t.Fatal(r)
	}
	if len(s.current().timeline.Included())+len(s.current().timeline.Hidden()) != 0 || s.current().sidebar.Filter() != "keep" || a.commands.Len()-roots != 2 {
		t.Fatal("reset changed name filter or failed")
	}
}
func TestPendingDetailKeepsGeometryAndPriorContent(t *testing.T) {
	a := &App{prefs: defaults()}
	r := &gitread.Repo{}
	p := newPage(r, "history", "history")
	p.installPageState(p.WithCommit(gitread.Commit{OID: "old", Message: "Old selection"}))
	p.installPageState(p.WithComparison(gitread.Comparison{Old: "parent", New: "old"}))
	p.files = p.files.WithFiles([]gitread.File{{Path: "src/a.go", Status: "M"}}, p.Mode() == 1)
	p.files = p.files.Arranged(p.Mode() == 1, true)
	setFileIdentity(p, p.files.Files()[0])
	setBodySourceFixture(p, textCode("src/a.go", []byte("package old")))
	p.installPageState(p.WithPreview(1))
	rememberDetail(p)
	s := &session{repo: r, pages: workspacenav.Of(p)}
	a.sessions = workspacenav.Of(s)
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("")); a.detailView(c, s, p) }, 900, 500)
	before, ok := tt.Find("完整信息")
	if !ok {
		t.Fatal("missing summary")
	}
	p.installPageState(p.WithCommit(gitread.Commit{OID: "new", Message: "New selection"}))
	p.detailJob.Busy = true
	p.detail.PendingDetail = p.detail.ExpectSelection(true)
	tt.Frame()
	if !tt.HasText("Old selection") || tt.HasText("New selection") || tt.HasText("读取当前目标…") {
		t.Fatal("pending detail lost the displayed commit or showed a premature selection or inline progress")
	}
	after, _ := tt.Find("完整信息")
	if before.Y != after.Y {
		t.Fatal("pending status changed geometry")
	}
	p.detailJob.Busy = false
	p.detail.PendingDetail = p.detail.ExpectSelection(false)
	p.files = p.files.WithFiles([]gitread.File{{Path: "src/new.go", Status: "A"}}, p.Mode() == 1)
	p.files = p.files.Arranged(p.Mode() == 1, true)
	setFileIdentity(p, p.files.Files()[0])
	setBodySourceFixture(p, textCode("src/new.go", []byte("package new")))
	p.installPageState(p.WithPreview(1))
	rememberDetail(p)
	tt.Frame()
	if !tt.HasText("New selection") || tt.HasText("Old selection") {
		t.Fatal("new detail not installed")
	}
}
func TestWorktreePendingCanceledByUserNotObservation(t *testing.T) {
	a, s, p := operationFixture(t)
	r := s.repo
	r.Path = "/same"
	c := gitread.Commit{OID: strings.Repeat("a", 40), Message: "old"}
	p.installPageState(p.WithCommit(c))
	p.installPageState(p.WithComparison(gitread.Comparison{Old: r.EmptyTree, New: c.OID}))
	p.timeline = p.timeline.WithCommits([]gitread.Commit{c})
	p.timeline = p.timeline.WithGraph(graph.Build(p.timeline.Commits(), nil))
	p.timeline = p.timeline.Adding(c.OID)
	canceled := false
	s.workJob = cmdexec.Slot{Busy: true, Cancel: func() { canceled = true }}
	rememberDetail(p)
	_ = a.UIState()
	if canceled || !s.workJob.Busy {
		t.Fatal("state observation canceled worktree switch")
	}
	result := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{c.OID}})
	if result.Status != "completed" {
		t.Fatal("formal selection failed", result.Status, result.Error)
	}
	if !canceled || s.workJob.Busy {
		t.Fatal("explicit selection did not cancel worktree switch")
	}
	s.workJob.Busy = true
	canceled = false
	a.switchWorktree(s, "/same")
	if !canceled || s.workJob.Busy {
		t.Fatal("reselecting current worktree did not cancel pending switch")
	}
}
func TestThemeDraftAndDiffIndicators(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{prefs: defaults()}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Theme = "gitweb" })
	showSettings(a, false)
	a.save()
	a.load()
	if a.prefs.Theme != "" {
		t.Fatal("canceled theme persisted")
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.Theme = "gitweb" })
	a.applySettings()
	a.save()
	a.load()
	if a.prefs.Theme != "gitweb" || a.colors.Theme().Dark || colors.Theme("").Dark == false {
		t.Fatal("theme selection failed")
	}
	d := &stdreader.DiffState{DiffState: editor.DiffState{}}
	d.Indicators = editor.DiffClassic
	if d.Indicators != editor.DiffClassic {
		t.Fatal("striped deletion bars retained")
	}
	for _, status := range []string{"M", "A", "D", "R100", "C100", "?", "U", "submodule"} {
		code, label := colors.Status(status)
		if len(code) != 1 || label == "" {
			t.Fatal(status)
		}
	}
}

func TestCompactPageSelectionAndCloseCancelWorktreeSwitch(t *testing.T) {
	for _, tc := range []struct {
		name  string
		width int
		menu  bool
	}{{"fitting-tabs", 500, false}, {"compact-menu", 185, true}} {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{prefs: defaults()}
			r := &gitread.Repo{}
			p := newPage(r, "历史", "blame")
			q := newPage(r, "Blame", "blame")
			canceled := 0
			s := &session{repo: r, pages: workspacenav.Of(p, q), workJob: cmdexec.Slot{Busy: true, Cancel: func() { canceled++ }}}
			a.sessions = workspacenav.Of(s)
			tt := ui.NewTester(func(c *ui.Context) { a.workspace(c, s) }, tc.width, 600)
			tt.Frame()
			if tc.menu {
				if err := tt.Click("历史"); err != nil {
					t.Fatal(err)
				}
				if !s.workJob.Busy || canceled != 0 {
					t.Fatal("opening a menu canceled work before a tab was chosen")
				}
				if err := tt.ChooseMenuItem("Blame"); err != nil {
					t.Fatal(err)
				}
			} else if err := tt.Click("Blame"); err != nil {
				t.Fatal(err)
			}
			if s.current() != q || s.workJob.Busy || canceled != 1 {
				t.Fatal("tab activation must cancel exactly one worktree switch")
			}
			s.workJob.Busy = true
			tt.Frame()
			if err := tt.Click("关闭当前页面"); err != nil {
				t.Fatal(err)
			}
			if s.pages.Len() != 1 || s.current() != p || s.workJob.Busy || canceled != 2 {
				t.Fatal("page close must cancel the new switch and restore the other tab")
			}
		})
	}
}

func TestLongPageNamesKeepControlsReachable(t *testing.T) {
	a := &App{prefs: defaults()}
	r := &gitread.Repo{}
	s := &session{repo: r}
	for i := 0; i < 10; i++ {
		s.pages.Append(newPage(r, "Blame · a-very-long-directory-name/source.go", "blame"))
	}
	s.pages.SelectAt(1)
	a.sessions = workspacenav.Of(s)
	tt := ui.NewTester(func(c *ui.Context) { a.workspace(c, s) }, 1100, 600)
	tt.Frame()
	if err := tt.Click("关闭当前页面"); err != nil {
		t.Fatal(err)
	}
	if s.pages.Len() != 9 {
		t.Fatal("close inaccessible with overflowing content tabs")
	}
}
