package app

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
	"xggit/internal/refname"
)

func TestSidebarOrderSharesOnlyMatchingSnapshots(t *testing.T) {
	a, s := sidebarScaleFixture(4)
	first, second, third, fourth := s.pages.At(0), s.pages.At(1), s.pages.At(2), s.pages.At(3)
	s.pages.Select(first)
	src := slices.Clone(s.refs)
	a.cachedSidebarRows(s, nil)
	for _, p := range []*page{second, third, fourth} {
		p.sidebar = p.sidebar.WithFilter("a")
	}
	third.sidebar = third.sidebar.WithSort("最近提交")
	fourth.sidebar = fourth.sidebar.WithOrders(map[string]sidebar.Order{"BRANCHES": {Order: "名称", StarredFirst: true}})
	key := s.repo.Identity()
	favorite := bookmark.Bookmark{Kind: "branch", Target: "refs/heads/dev-0399"}
	a.prefs.Stars[key] = []bookmark.Bookmark{favorite}
	for _, p := range []*page{second, third, fourth} {
		before := capturePageSidebar(p)
		state := a.pageSidebarState(s, p, s.referenceLookup())
		if state.Token != a.sidebarPageToken(s, p) || !reflect.DeepEqual(before, capturePageSidebar(p)) || s.current() != first {
			t.Fatal("query changed page or token")
		}
	}
	one, two := first.sidebarRefOrder, second.sidebarRefOrder
	if !one.Present() || !two.Present() || one == two || !one.SharesSource(two) || !one.SharesSorted(two) || two.Lends(s.refs) {
		t.Fatal("expected detached shared input and sorted references, but private validation state")
	}
	if !slices.Equal(s.refs, src) || third.sidebarRefOrder.SharesSorted(one) || third.sidebarRefOrder.At(0).Time != 399 || fourth.sidebarRefOrder.At(0).Name != favorite.Target {
		t.Fatal("page-specific sorting lost or live references modified")
	}
	a.prefs.Stars[key] = nil
	a.pageSidebarState(s, fourth, s.referenceLookup())
	if fourth.sidebarRefOrder.At(0).Name == favorite.Target {
		t.Fatal("stale favorite order")
	}
	s.refs[0].OID = "changed"
	a.cachedSidebarRows(s, nil)
	a.pageSidebarState(s, second, s.referenceLookup())
	if first.sidebarRefOrder.At(0).OID != "changed" || second.sidebarRefOrder.At(0).OID != "changed" || one.At(0).OID == "changed" || two.At(0).OID == "changed" {
		t.Fatal("in-place refresh did not isolate old and new inputs")
	}
}

func TestSidebarSelectedModeInvalidatesOnScopeChange(t *testing.T) {
	a, s := sidebarScaleFixture(1)
	p := s.current()
	p.sidebar = p.sidebar.WithMode("选定引用")
	p.sidebar = p.sidebar.WithCollapsed(map[string]bool{"REMOTE / origin": false})
	p.timeline = p.timeline.WithReferenceMode("all")
	count := func() int {
		n := 0
		for _, r := range a.sideRows(s) {
			if refname.IsReference(r.Kind) {
				n++
			}
		}
		return n
	}
	if n := count(); n != len(s.refs) {
		t.Fatalf("all scope: %d", n)
	}
	full := a.sidebarProjectionToken(s)
	p.timeline = p.timeline.WithReferenceMode("selected")
	if n := count(); n != 0 || a.sidebarProjectionToken(s) == full {
		t.Fatalf("empty selection reused all references: count=%d sameToken=%v", n, a.sidebarProjectionToken(s) == full)
	}
	p.timeline = p.timeline.WithIncluded(map[string]bool{s.refs[0].Name: true})
	if n := count(); n != 1 {
		t.Fatalf("selected scope: %d", n)
	}
	selected := a.sidebarProjectionToken(s)
	p.installPageState(p.WithKind("file"))
	if n := count(); n != 0 || a.sidebarProjectionToken(s) == selected {
		t.Fatalf("fixed page reused selected references: count=%d", n)
	}
	p.installPageState(p.WithKind("history"))
	if n := count(); n != 1 {
		t.Fatalf("dynamic scope lost: %d", n)
	}

	// This dependency is confined to the selected-only view.
	p.sidebar = p.sidebar.WithMode("全部")
	all := a.sidebarProjectionToken(s)
	p.timeline = p.timeline.WithReferenceMode("all")
	if a.sidebarProjectionToken(s) != all {
		t.Fatal("unrelated scope change invalidated unfiltered rows")
	}
}

func TestSidebarSelectedModeFollowsHistoryScope(t *testing.T) {
	a, p, wait, main, topic := referenceFixture(t)
	s := a.current()
	before := viewerFingerprint(t, p.repo.Path)
	preferenceRun(t, a, "sidebar.configure", preferenceExample{Mode: "selected"})
	sidebarRun(t, a, "tree.expand", sidebarInput{Tree: "sidebar", Expanded: cmdexec.Bool(true)})
	visible := func(ref string) bool {
		return slices.ContainsFunc(a.sideRows(s), func(row sideRow) bool { return row.Target == ref && refname.IsReference(row.Kind) })
	}
	token := a.UIState().Repositories[0].Pages[0].Sidebar.Token
	if !visible(main) || !visible(topic) {
		t.Fatal("missing initial branches")
	}
	runScope(t, a, wait, "only", topic, nil)
	if visible(main) || !visible(topic) {
		t.Fatal("selected scope did not filter branches")
	}
	result := a.ExecuteUICommand(a.pageExportRequest("tree.expand", treeExample{Tree: "sidebar", Page: p.ID(), Expanded: cmdexec.Bool(false), ProjectionToken: token}))
	if result.Status != "rejected" || !visible(topic) {
		t.Fatal("accepted expansion for stale scope", result.Status)
	}
	runScope(t, a, wait, "include", topic, cmdexec.Bool(false))
	if !visible(main) || !visible(topic) || p.timeline.ReferenceMode() != "all" {
		t.Fatal("last removal did not restore all branches")
	}
	if !reflect.DeepEqual(before, viewerFingerprint(t, p.repo.Path)) {
		t.Fatal("scope navigation wrote the repository")
	}
}

// A single command fence includes background pages. Validate reference changes
// against the repository without merging page-owned views or command identities.
func TestSidebarObservationRechecksLiveReferences(t *testing.T) {
	a, s := sidebarScaleFixture(3)
	s.pages.At(1).sidebar = s.pages.At(1).sidebar.WithFilter("topic")
	s.pages.At(2).sidebar = s.pages.At(2).sidebar.WithOrders(map[string]sidebar.Order{"REMOTE / saved": {Order: "名称"}})
	s.worktrees = []gitread.Worktree{{Path: "/tree", Head: s.repo.Head, Branch: "refs/heads/one"}}
	prior := a.UIState()
	assertChange := func() {
		t.Helper()
		got := a.observeState(observeTokenOnly).State
		repo := got.Repositories[0]
		if got.Token == prior.Token || repo.SidebarToken == prior.Repositories[0].SidebarToken {
			t.Fatal("stale repository token")
		}
		for i, p := range s.pages.All() {
			value := repo.Pages[i].Sidebar
			if value.Token == prior.Repositories[0].Pages[i].Sidebar.Token || !reflect.DeepEqual(value, a.pageSidebarState(s, p, s.referenceLookup())) {
				t.Fatal("stale page or mixed settings", i)
			}
		}
		if next := a.UIState(); next.Token != got.Token {
			t.Fatal("public state disagrees")
		}
		prior = got
	}
	end := &s.refs[len(s.refs)-1]
	end.Kind, end.Name = "remote", "refs/remotes/added/topic"
	assertChange()
	if v := prior.Repositories[0]; v.SidebarPreferences.GroupCount != 8 || v.Pages[2].Sidebar.Preferences.GroupCount != 9 || v.Pages[1].Sidebar.Filter != "topic" {
		t.Fatal("lost live group or page-specific overrides")
	}
	end.Upstream = "refs/remotes/other/topic"
	assertChange()
	s.worktrees[0].Branch = "refs/heads/two"
	assertChange()
	s.worktrees[0].Bare = true
	assertChange()
	before := prior.Repositories[0].Pages[0].Sidebar.Token
	s.pages.At(1).sidebar = s.pages.At(1).sidebar.WithFilter("another")
	got := a.UIState()
	if got.Repositories[0].Pages[0].Sidebar.Token != before || got.Repositories[0].Pages[1].Sidebar.Token == prior.Repositories[0].Pages[1].Sidebar.Token {
		t.Fatal("filter changes crossed page boundaries")
	}
}

func TestSidebarRowKeyExactFieldsAndEffectiveCursor(t *testing.T) {
	input := []sideRow{
		{},
		{Group: "REMOTE / origin", Kind: "remote", Target: "a:b", Path: "file:line:3"},
		{Group: "🧰", Kind: "工作区", Target: "a\x00b", Path: "/dir:name"},
		{Group: "A", Kind: "B", Target: strings.Repeat("a", 1024), Path: "end"},
	}
	for i, row := range input {
		key := fmt.Sprintf("%s:%s:%s:%s", row.Group, row.Kind, row.Target, row.Path)
		if sidebar.RowKey(row) != key || !sidebar.KeyMatches(row, key) || sidebar.CursorIndex(input, key) != i || sidebar.EffectiveCursor(input, key) != key {
			t.Fatal("row key changed", i)
		}
		for _, other := range []string{"", key + "x", "x" + key[1:], key[1:]} {
			if sidebar.KeyMatches(row, other) {
				t.Fatal("partial match", i, other)
			}
		}
	}
	if sidebar.EffectiveCursor(input, "") != "" || sidebar.EffectiveCursor(input, "unknown") != sidebar.RowKey(input[0]) || sidebar.EffectiveCursor(nil, "missing") != "" {
		t.Fatal("changed empty or stale cursor fallback")
	}
}

func TestSidebarClosedGroupsCountMatchesWithoutInstallingDefaults(t *testing.T) {
	a, s := sidebarScaleFixture(1)
	p := s.current()
	p.sidebar = p.sidebar.WithCollapsed(nil)
	p.sidebar = p.sidebar.WithFilterCollapsed(map[string]bool{"最近": true, "TAGS": true, "REMOTE / origin": true, "BRANCHES": true})
	p.sidebar = p.sidebar.WithFilter("Dev")
	for i := range 16 {
		a.prefs.Recent[s.repo.Identity()] = append(a.prefs.Recent[s.repo.Identity()], bookmark.Bookmark{Label: fmt.Sprintf("DeV%d", i), Kind: "branch", Target: fmt.Sprint(i)})
	}
	rows, view := a.sidebarRowsSnapshot(s)
	var headers []string
	for _, r := range rows {
		if !r.Header {
			t.Fatal("closed group exposed child", r)
		}
		headers = append(headers, r.Label)
	}
	if !slices.Equal(headers, []string{"▸ 最近  8", "▸ BRANCHES  400", "▸ REMOTE / origin  400"}) || p.sidebar.Collapsed() != nil || !view.Closed("BRANCHES") {
		t.Fatal(headers, p.sidebar.Collapsed(), view)
	}
	rows[0].Label = "mutated"
	view.FilterCollapsed["BRANCHES"] = false
	next, fresh := a.sidebarRowsSnapshot(s)
	if next[0].Label == "mutated" || !fresh.Closed("BRANCHES") {
		t.Fatal("public rows share writable data")
	}
	p.sidebar = p.sidebar.WithFilter("missing-xyz")
	none, empty := a.sidebarRowsSnapshot(s)
	if len(none) != 0 || p.sidebar.Collapsed() != nil || !empty.Collapsed["REMOTE / origin"] {
		t.Fatal("empty group or detached default changed", none, empty)
	}
	p.sidebar = p.sidebar.WithFilter("")
	p.sidebar = p.sidebar.WithCollapsed(map[string]bool{"BRANCHES": false, "TAGS": false, "REMOTE / origin": false})
	p.sidebar = p.sidebar.WithMode("仅引用")
	p.membership = p.membership.WithVisible(map[string]bool{s.refs[0].Name: true})
	p.timeline = p.timeline.WithHidden(map[string]bool{s.refs[0].Name: true})
	p.timeline = p.timeline.WithIncluded(map[string]bool{s.refs[0].Name: true})
	if len(a.sideRows(s)) != 0 {
		t.Fatal("hidden references must stay hidden in scoped rows")
	}
}
