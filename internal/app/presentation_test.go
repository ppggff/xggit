package app

import (
	"fmt"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/history"

	"xggit/internal/bookmark"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
	"xggit/internal/refname"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestSidebarColumnsAndHoverActions(t *testing.T) {
	a := &App{prefs: defaults()}
	s := &session{repo: &gitread.Repo{Bare: true, Common: "test"}, refs: []gitread.Ref{{Name: "refs/heads/a", Kind: "branch"}, {Name: "refs/heads/folder/child", Kind: "branch"}}}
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
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{"refs/heads/a": true})
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{})
	s.current().timeline = s.current().timeline.WithReferenceMode("selected")
	a.sessions = workspacenav.Of(s)
	tt := ui.NewTester(func(c *ui.Context) { a.sidebar(c, s) }, 300, 500)
	leaf, ok := tt.Find("a")
	if !ok {
		t.Fatal("missing leaf")
	}
	folder, ok := tt.Find("folder")
	if !ok || folder.X != leaf.X {
		t.Fatalf("folder and leaf names moved: %v %v", folder, leaf)
	}
	if _, ok := tt.Find("＋"); ok {
		t.Fatal("idle actions visible")
	}
	tt.Move(leaf.X+4, leaf.Y+leaf.H/2)
	if hide, ok := tt.Find("隐藏此引用"); !ok || markerInkColors(tt, hide) < 2 {
		t.Fatal("hover actions unavailable")
	}
	checks := 0
	for _, text := range tt.Texts() {
		if text == "✓" {
			checks++
		}
	}
	if checks != 1 {
		t.Fatalf("hover renders %d scope checks", checks)
	}
	if selection, ok := tt.Find("加入/移出历史范围"); !ok || selection.X+selection.W != 284 {
		t.Fatalf("rightmost button should meet the scrollbar gutter: %v", selection)
	}
	hovered, _ := tt.Find("a")
	if hovered.X != leaf.X {
		t.Fatal("hover shifted name")
	}
	tt.Move(295, 490)
	if _, ok := tt.Find("隐藏此引用"); ok {
		t.Fatal("actions remained after mouse left")
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{})
	{
		nextHidden := s.current().timeline.Hidden()
		nextHidden["refs/heads/a"] = true
		s.current().timeline = s.current().timeline.WithHidden(nextHidden)
	}
	tt.Frame()
	hidden, _ := tt.Find("a")
	if hidden.X != leaf.X {
		t.Fatal("scope marker shifted name")
	}
}

func TestRefsOnlyPreservesHistoryScope(t *testing.T) {
	a := &App{prefs: defaults()}
	s := &session{repo: &gitread.Repo{Common: "test"}, refs: []gitread.Ref{{Name: "refs/heads/a", Kind: "branch"}, {Name: "refs/tags/v1", Kind: "tag"}}, worktrees: []gitread.Worktree{{Path: "other"}}}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().membership = s.current().membership.WithVisible(map[string]bool{"refs/heads/a": true})
	s.current().sidebar = s.current().sidebar.WithMode("仅引用")
	s.current().sidebar = s.current().sidebar.WithCollapsed(map[string]bool{})
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{"refs/heads/a": true})
	s.current().timeline = s.current().timeline.WithReferenceMode("selected")
	a.prefs.Stars["test"] = []bookmark.Bookmark{{Kind: "commit", Target: "abc", Label: "commit"}, {Kind: "branch", Target: "refs/heads/a", Label: "a"}}
	rows := a.sideRows(s)
	n := 0
	for _, r := range rows {
		if !r.Header && !r.Folder {
			n++
			if !refname.IsReference(r.Kind) {
				t.Fatal(r)
			}
		}
	}
	if n != 2 || !s.current().timeline.Included()["refs/heads/a"] {
		t.Fatal("lost reference or changed history")
	}
}

func TestCommitCopiesUseFullMessageAndConfiguredHash(t *testing.T) {
	a := &App{prefs: defaults()}
	a.prefs.HashLength = 12
	co := gitread.Commit{OID: strings.Repeat("abcdef", 7)[:40], Message: "Subject\n\nFull body\n\nTrailer: value"}
	if a.short(co.OID) != co.OID[:12] || co.Message != "Subject\n\nFull body\n\nTrailer: value" {
		t.Fatal("hash presentation altered original commit data")
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.HashLength = 15 })
	showSettings(a, false)
	if len(a.short(co.OID)) != 12 {
		t.Fatal("cancel leaked draft")
	}
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.HashLength = 15 })
	a.applySettings()
	if len(a.short(co.OID)) != 15 {
		t.Fatal("save failed")
	}
	a.prefs.HashLength = 64
	if a.short(co.OID) != co.OID {
		t.Fatal("short OID overflow")
	}
}
func TestMetadataTooltipTimes(t *testing.T) {
	now := time.Unix(1800000000, 0)
	for _, tc := range []struct {
		stamp int64
		want  string
	}{{0, "未记录时间"}, {now.Unix() - 90, "1分钟前"}, {now.Unix() + 7200, "2小时后"}} {
		if got := relativeTime(tc.stamp, now); got != tc.want {
			t.Fatal(got)
		}
	}
	co := gitread.Commit{Author: "Alice", Time: now.Unix() - 3600}.WithIdentity(gitread.CommitIdentity{Email: "a@test", Committer: "Bob", CommitterEmail: "b@test", CommitTime: now.Unix() - 60})
	if got := english.History().Person(co); !strings.Contains(got, "Alice <a@test>") || !strings.Contains(got, "Bob <b@test>") {
		t.Fatal(got)
	}
	if got := english.History().Date(co, now); !strings.Contains(got, "1小时前") || !strings.Contains(got, "1分钟前") {
		t.Fatal(got)
	}
}

func TestSidebarActionsStayOutsideScrollTrack(t *testing.T) {
	a := &App{prefs: defaults()}
	s := &session{repo: &gitread.Repo{Bare: true, Common: "test"}}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().sidebar = s.current().sidebar.WithCollapsed(map[string]bool{})
	for i := 0; i < 100; i++ {
		s.refs = append(s.refs, gitread.Ref{Name: fmt.Sprintf("refs/heads/branch-%03d", i), Kind: "branch"})
	}
	a.sessions = workspacenav.Of(s)
	tt := ui.NewTester(func(c *ui.Context) { a.sidebar(c, s) }, 300, 300)
	row, ok := tt.Find("branch-000")
	if !ok {
		t.Fatal("missing row")
	}
	tt.Move(row.X+4, row.Y+row.H/2)
	more, ok := tt.Find("☆")
	if !ok || more.X+more.W > 282 {
		t.Fatalf("scroll track overlaps action %v", more)
	}
}
func TestConditionSummaryGroupsReferenceLabels(t *testing.T) {
	s := &session{}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{"refs/heads/a": true, "refs/tags/v1": true})
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{"refs/remotes/origin/old": true})
	s.current().timeline = s.current().timeline.WithReferenceMode("selected")
	p := s.current()
	{
		nextQuery := p.timeline.Query()
		nextQuery.Text = "fix"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Kind = "提交信息"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	got := history.SummarizeConditions(p.timeline.PageFilters(p.Kind(), english.Text(nil)), english.Text(nil))
	if got != "引用：a、v1 · 隐藏：origin/old · 提交信息：fix" {
		t.Fatal(got)
	}
}

func TestMouseActionFocusDoesNotPinSidebarButtons(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{prefs: defaults()}
	s := &session{repo: &gitread.Repo{Bare: true, Common: "test"}, refs: []gitread.Ref{{Name: "refs/heads/a", Kind: "branch"}}}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().sidebar = s.current().sidebar.WithCollapsed(map[string]bool{})
	a.sessions = workspacenav.Of(s)
	tt := ui.NewTester(func(c *ui.Context) { a.sidebar(c, s) }, 300, 400)
	r, _ := tt.Find("a")
	tt.Move(r.X+4, r.Y+r.H/2)
	if err := tt.Click("☆"); err != nil {
		t.Fatal(err)
	}
	tt.Move(298, 398)
	if _, ok := tt.Find("隐藏此引用"); ok {
		t.Fatal("mouse action focus pinned buttons after pointer left")
	}
	if _, ok := tt.Find("⋯"); ok {
		t.Fatal("redundant more button remains")
	}
}
func TestSidebarDisplayModesAndLegacyRestore(t *testing.T) {
	s := &session{repo: &gitread.Repo{Path: "repo"}}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().membership = s.current().membership.WithVisible(map[string]bool{"inside": true, "hidden": true})
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{"hidden": true})
	for _, tc := range []struct {
		mode, kind, target string
		want               bool
	}{
		{"全部", "working", "", true}, {"全部", "branch", "outside", true},
		{"仅引用", "branch", "inside", true}, {"仅引用", "tag", "outside", false}, {"仅引用", "branch", "hidden", false},
		{"隐藏的", "tag", "hidden", true}, {"隐藏的", "remote", "inside", false}, {"隐藏的", "working", "", false},
	} {
		s.current().sidebar = s.current().sidebar.WithMode(tc.mode)
		if got := sidebarSource(s).Allows(tc.kind, tc.target); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	a := &App{prefs: defaults(), startup: startupState{}.WithSessions([]savedSession{{Path: "repo", RefsOnly: true}})}
	a.restoreSession(s)
	if s.current().sidebar.Scope() != "仅引用" {
		t.Fatal("legacy mode lost")
	}
	s.current().sidebar = s.current().sidebar.WithMode("隐藏的")
	a.sessions = workspacenav.Of(s)
	a.captureSessions()
	if a.prefs.OpenSessions[0].Pages[0].Sidebar.Mode != "隐藏的" || a.prefs.OpenSessions[0].RefsOnly {
		t.Fatal("new mode not saved independently")
	}
}

func TestSidebarSelectionAndFavoriteStayInTheirColumns(t *testing.T) {
	for _, width := range []int{180, 235, 300} {
		a := &App{prefs: defaults()}
		s := &session{
			repo: &gitread.Repo{Path: "/repo", Common: "test", Branch: "main"},
			refs: []gitread.Ref{{Name: "refs/heads/main", Kind: "branch"}, {Name: "refs/heads/topic", Kind: "branch"}},
			worktrees: []gitread.Worktree{
				{Path: "/repo", Head: "abc", Branch: "refs/heads/main"},
				{Path: "/other", Head: "def", Branch: "refs/heads/topic"},
			},
		}
		p := newPage(s.repo, "history", "history")
		s.pages = workspacenav.Of(p)
		p.sidebar = p.sidebar.WithCollapsed(map[string]bool{"收藏": true})
		p.timeline = p.timeline.WithIncluded(map[string]bool{"refs/heads/main": true})
		p.timeline = p.timeline.WithReferenceMode("selected")
		a.prefs.Stars[s.repo.Identity()] = []bookmark.Bookmark{{Kind: "branch", Target: "refs/heads/main", Label: "main"}}
		a.sessions = workspacenav.Of(s)
		tt := ui.NewTester(func(c *ui.Context) { a.sidebar(c, s) }, width, 500)
		find := func(label string) ui.Rect {
			t.Helper()
			rect, ok := tt.Find(label)
			if !ok {
				t.Fatalf("width %d: missing %q", width, label)
			}
			return rect
		}
		hover := func(rect ui.Rect) { tt.Move(rect.X+2, rect.Y+rect.H/2) }
		sameColumn := func(a, b ui.Rect) bool { return a.X == b.X && a.W == b.W && a.H == b.H }
		current, selected, starred := find("当前工作区"), find("历史范围标记"), find("已收藏")
		if !sameColumn(current, selected) || markerInkColors(tt, current) < 2 || markerInkColors(tt, starred) < 2 {
			t.Fatal("idle markers missing or misaligned", width, current, selected, starred)
		}
		hover(current)
		if b := find("定位此工作区的 HEAD，不切换工作区"); b != current || markerInkColors(tt, b) < 2 {
			t.Fatal("current worktree check moved or disappeared on hover", width, b, current)
		}
		hover(find("other · topic"))
		if b := find("定位此工作区的 HEAD，不切换工作区"); !sameColumn(b, current) || !tt.HasText("＋") {
			t.Fatal("unselected worktree plus is missing or misaligned", width, b, current)
		}
		hover(find("main"))
		include, hide, favorite := find("加入/移出历史范围"), find("隐藏此引用"), find("收藏 / 取消收藏")
		if include != selected || favorite != starred {
			t.Fatal("hovered branch buttons moved from the idle markers", width, include, selected, favorite, starred)
		}
		if include.W != 16 || include.H != 16 || hide.W != include.W || hide.H != include.H ||
			favorite.W != include.W || favorite.H != include.H ||
			hide.X-(favorite.X+favorite.W) != 2 || include.X-(hide.X+hide.W) != 2 ||
			include.X+include.W != float32(width)-16 {
			t.Fatal("branch buttons have inconsistent dimensions or gaps", width, include, hide, favorite)
		}
		hover(find("topic"))
		if !sameColumn(find("加入/移出历史范围"), selected) || !sameColumn(find("收藏 / 取消收藏"), starred) {
			t.Fatal("unselected branch actions do not align", width)
		}
		tt.Move(float32(width-2), 490)
		if find("当前工作区") != current || find("历史范围标记") != selected || find("已收藏") != starred {
			t.Fatal("idle markers moved after pointer left", width)
		}
	}
}

func markerInkColors(tt *ui.Tester, r ui.Rect) int {
	colors := map[[4]uint32]bool{}
	for y := int(r.Y) + 1; y < int(r.Y+r.H)-1; y++ {
		for x := int(r.X) + 1; x < int(r.X+r.W)-1; x++ {
			red, green, blue, alpha := tt.Image().At(x, y).RGBA()
			colors[[4]uint32{red, green, blue, alpha}] = true
		}
	}
	return len(colors)
}

func relativeTime(stamp int64, now time.Time, locale ...string) string {
	return english.History(locale...).RelativeTime(stamp, now)
}
