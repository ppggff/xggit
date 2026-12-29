package app

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func orderFixture() (*App, *session) {
	r := &gitread.Repo{Path: "/repo", Common: "/repo/.git"}
	p := newPage(r, "history", "history")
	s := &session{repo: r, pages: workspacenav.Of(p)}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().sidebar = s.current().sidebar.WithSort("名称")
	s.current().sidebar = s.current().sidebar.WithCollapsed(map[string]bool{"REMOTE / origin": false})
	s.current().sidebar = s.current().sidebar.WithOrders(map[string]sidebar.Order{})
	return &App{prefs: defaults(), sessions: workspacenav.Of(s)}, s
}
func TestIndependentRefOrdersAndFolderFavoriteComposition(t *testing.T) {
	a, s := orderFixture()
	s.refs = []gitread.Ref{{Name: "refs/heads/a", Kind: "branch", Time: 1}, {Name: "refs/heads/z/new", Kind: "branch", Time: 9}, {Name: "refs/heads/z/old", Kind: "branch", Time: 2}, {Name: "refs/tags/a", Kind: "tag", Time: 1}, {Name: "refs/tags/z", Kind: "tag", Time: 8}, {Name: "refs/remotes/origin/a", Kind: "remote", Time: 1}, {Name: "refs/remotes/origin/z", Kind: "remote", Time: 5}}
	original := append([]gitread.Ref(nil), s.refs...)
	s.current().sidebar = s.current().sidebar.WithOrder("BRANCHES", sidebar.Order{Order: "最近提交", FoldersFirst: true, StarredFirst: true})
	s.current().sidebar = s.current().sidebar.WithOrder("TAGS", sidebar.Order{Order: "名称"})
	s.current().sidebar = s.current().sidebar.WithOrder("REMOTE / origin", sidebar.Order{Order: "最近提交"})
	a.prefs.Stars[s.repo.Common] = []bookmark.Bookmark{{Kind: "branch", Target: "refs/heads/z/old"}}
	var branchLeaves, tags, remote []string
	for _, r := range a.sideRows(s) {
		switch r.Group {
		case "BRANCHES":
			if !r.Folder {
				branchLeaves = append(branchLeaves, r.Target)
			}
		case "TAGS":
			tags = append(tags, r.Target)
		case "REMOTE / origin":
			remote = append(remote, r.Target)
		}
	}
	if !reflect.DeepEqual(branchLeaves, []string{"refs/heads/z/old", "refs/heads/z/new", "refs/heads/a"}) || len(tags) != 2 || len(remote) != 2 || tags[0] != "refs/tags/a" || remote[0] != "refs/remotes/origin/z" {
		t.Fatal(branchLeaves, tags, remote)
	}
	if !reflect.DeepEqual(s.refs, original) {
		t.Fatal("mutated Git refs")
	}
	s.current().sidebar = s.current().sidebar.WithSort("最近提交")
	if s.current().sidebar.Group("TAGS").Order != "名称" {
		t.Fatal("default overrode custom group")
	}
	s.current().sidebar = s.current().sidebar.WithoutOrder("TAGS")
	if s.current().sidebar.Group("TAGS").Order != "最近更新" {
		t.Fatal("tag default not inherited")
	}
}
func TestWorktreeModuleAndStashOrders(t *testing.T) {
	a, s := orderFixture()
	s.repo.Path = "/z/current"
	s.worktrees = []gitread.Worktree{{Path: "/a/zero"}, {Path: "/z/current"}, {Path: "/b/alpha"}}
	before := append([]gitread.Worktree(nil), s.worktrees...)
	s.current().sidebar = s.current().sidebar.WithOrder("WORKTREES", sidebar.Order{Order: "当前工作区优先"})
	if got := sidebarSource(s).SortedWorktrees(); got[0].Path != s.repo.Path || got[1].Path != "/b/alpha" {
		t.Fatal(got)
	}
	s.current().sidebar = s.current().sidebar.WithOrder("WORKTREES", sidebar.Order{Order: "路径"})
	if got := sidebarSource(s).SortedWorktrees(); got[0].Path != "/a/zero" {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(s.worktrees, before) {
		t.Fatal("mutated worktrees")
	}
	s.modules = []gitread.File{{Path: "a/z"}, {Path: "z/a"}}
	s.current().sidebar = s.current().sidebar.WithOrder("SUBMODULES · 工作区 HEAD", sidebar.Order{Order: "名称"})
	if got := sidebarSource(s).SortedModules(); got[0].Path != "z/a" {
		t.Fatal(got)
	}
	s.stashes = []gitread.Ref{{Name: "stash@{0}", OID: "new"}, {Name: "stash@{1}", OID: "old"}}
	s.current().sidebar = s.current().sidebar.WithSort("最近提交")
	var got []string
	for _, r := range a.sideRows(s) {
		if r.Group == "STASHES" {
			got = append(got, r.Target)
		}
	}
	if !reflect.DeepEqual(got, []string{"new", "old"}) {
		t.Fatal(got)
	}
}
func TestFavoriteMoveInFilteredOrderPreservesHiddenAndOtherRepository(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a, s := orderFixture()
	xs := []bookmark.Bookmark{{Kind: "commit", Target: "1", Label: "keep A"}, {Kind: "commit", Target: "hidden", Label: "hidden"}, {Kind: "commit", Target: "2", Label: "keep B"}, {Kind: "commit", Target: "3", Label: "keep C"}}
	a.prefs.Stars[s.repo.Common] = append([]bookmark.Bookmark(nil), xs...)
	a.prefs.Stars["other"] = []bookmark.Bookmark{{Target: "other"}}
	s.current().sidebar = s.current().sidebar.WithFilter("keep")
	move := func(b bookmark.Bookmark, direction string) {
		t.Helper()
		preferenceRun(t, a, "favorite.move", preferenceExample{Kind: b.Kind, Target: b.Target, Direction: direction})
	}
	move(xs[3], "first")
	got := a.prefs.Stars[s.repo.Common]
	if got[0].Target != "3" || got[1].Target != "hidden" || got[2].Target != "1" || got[3].Target != "2" {
		t.Fatal(got)
	}
	if a.prefs.Stars["other"][0].Target != "other" || s.current().sidebar.Group("收藏").Order != "自定义顺序" {
		t.Fatal("wrong repo/order")
	}
	move(xs[3], "up")
	if !reflect.DeepEqual(got, a.prefs.Stars[s.repo.Common]) {
		t.Fatal("boundary move changed data")
	}
	move(xs[3], "last")
	if !reflect.DeepEqual(a.prefs.Stars[s.repo.Common], xs) {
		t.Fatal(a.prefs.Stars[s.repo.Common])
	}
	// A move from an automatic sort adopts that complete ordering, without dropping filtered-out entries.
	s.current().sidebar = s.current().sidebar.WithFilter("")
	s.current().sidebar = s.current().sidebar.WithOrder("收藏", sidebar.Order{Order: "名称"})
	sorted := a.sidebarSource(s).Bookmarks("收藏")
	move(sorted[len(sorted)-1], "first")
	if a.prefs.Stars[s.repo.Common][0] != sorted[len(sorted)-1] || len(a.prefs.Stars[s.repo.Common]) != 4 {
		t.Fatal(a.prefs.Stars)
	}
}
func TestRecentFilterFindsOlderRecordAndBookmarkPathsStayDistinct(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a, s := orderFixture()
	for i := 0; i < 20; i++ {
		a.prefs.Recent[s.repo.Common] = append(a.prefs.Recent[s.repo.Common], bookmark.Bookmark{Kind: "commit", Target: fmt.Sprint(i), Label: fmt.Sprintf("entry %02d", i)})
	}
	s.current().sidebar = s.current().sidebar.WithFilter("entry 19")
	var found bool
	for _, r := range a.sideRows(s) {
		if r.Group == "最近" && r.Target == "19" {
			found = true
		}
	}
	if !found {
		t.Fatal("filter only searched first eight")
	}
	one := bookmark.Bookmark{Kind: "file", Target: "same", Path: "a", Label: "A"}
	two := bookmark.Bookmark{Kind: "file", Target: "same", Path: "b", Label: "B"}
	toggleFavoriteForTest(t, a, s, one)
	toggleFavoriteForTest(t, a, s, two)
	if len(a.prefs.Stars[s.repo.Common]) != 2 {
		t.Fatal("path identity collapsed")
	}
	toggleFavoriteForTest(t, a, s, one)
	if len(a.prefs.Stars[s.repo.Common]) != 1 || a.prefs.Stars[s.repo.Common][0].Path != "b" {
		t.Fatal(a.prefs.Stars)
	}
}
func TestGroupOrderPersistsWithoutMutableSnapshot(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a, s := orderFixture()
	o := sidebar.Order{Order: "最近提交", FoldersFirst: true, StarredFirst: true}
	preferenceRun(t, a, "sidebar.configure", preferenceExample{Group: "branches", Sort: "recent", FoldersFirst: cmdexec.Bool(true), StarredFirst: cmdexec.Bool(true)})
	data, e := json.Marshal(a.prefs)
	if e != nil {
		t.Fatal(e)
	}
	var loaded prefs
	if e = json.Unmarshal(data, &loaded); e != nil {
		t.Fatal(e)
	}
	s.current().sidebar = s.current().sidebar.WithOrder("BRANCHES", sidebar.Order{Order: "名称"})
	if a.prefs.OpenSessions[0].Pages[0].Sidebar.GroupSort["BRANCHES"] != o {
		t.Fatal("snapshot aliased")
	}
	fresh := &session{repo: s.repo, pages: workspacenav.Of(newPage(s.repo, "history", "history"))}
	a.startup = a.startup.WithSessions(loaded.OpenSessions)
	a.restoreSession(fresh)
	if fresh.current().sidebar.Group("BRANCHES") != o {
		t.Fatal(fresh.current().sidebar.Orders())
	}
	fresh.current().sidebar = fresh.current().sidebar.WithOrder("BRANCHES", sidebar.Order{Order: "名称"})
	if loaded.OpenSessions[0].Pages[0].Sidebar.GroupSort["BRANCHES"] != o {
		t.Fatal("restore aliased saved descriptor")
	}
}
func TestGroupMenuAndFavoriteReorderAreLocalized(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	for _, locale := range []string{"zh-Hans", "en"} {
		a, s := orderFixture()
		a.prefs.Language = locale
		tt := ui.NewTester(func(c *ui.Context) {
			plan := a.newNavigationMenuPlan(s)
			frame := navigationMenuFixture(plan, a.sidebarMenu(plan).GroupSort("BRANCHES"))
			ui.MenuButton(c.Key(plan.token), "group", func(m *ui.Menu) { renderNavigationMenuFixture(a, m, frame) })
		}, 280, 300)
		tt.SetLocale(locale)
		if e := tt.Click("group"); e != nil {
			t.Fatal(e)
		}
		if e := tt.ChooseMenuItem(localize(locale, "收藏优先")); e != nil {
			t.Fatal(e)
		}
		if !s.current().sidebar.Group("BRANCHES").StarredFirst {
			t.Fatal("menu did not set order")
		}
	}
}

func TestFavoriteRecentVisitLeavesUnknownItemsInCustomOrder(t *testing.T) {
	a, s := orderFixture()
	unknownZ := bookmark.Bookmark{Kind: "commit", Target: "z", Label: "Z"}
	known := bookmark.Bookmark{Kind: "branch", Target: "b", Label: "B"}
	unknownA := bookmark.Bookmark{Kind: "commit", Target: "a", Label: "A"}
	raw := []bookmark.Bookmark{unknownZ, known, unknownA}
	a.prefs.Stars[s.repo.Common] = append([]bookmark.Bookmark(nil), raw...)
	a.prefs.Recent[s.repo.Common] = []bookmark.Bookmark{known}
	s.current().sidebar = s.current().sidebar.WithOrder("收藏", sidebar.Order{Order: "最近访问"})
	if got := a.sidebarSource(s).Bookmarks("收藏"); !reflect.DeepEqual(got, []bookmark.Bookmark{known, unknownZ, unknownA}) {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(a.prefs.Stars[s.repo.Common], raw) {
		t.Fatal("display sort changed custom order")
	}
}

func TestLegacySessionKeepsDefaultSortWhenFieldIsMissing(t *testing.T) {
	a, s := orderFixture()
	a.startup = a.startup.WithSessions([]savedSession{{Path: s.repo.Path, SideSort: ""}})
	a.restoreSession(s)
	if s.current().sidebar.Sort() != "名称" || s.current().sidebar.Group("BRANCHES").Order != "名称" {
		t.Fatal(s.current().sidebar.Sort())
	}
}
