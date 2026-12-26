package sidebar

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/gitread"
	"xggit/internal/refname"
)

func TestReferenceOrderSharesFrozenListsWithoutBorrowingFavorites(t *testing.T) {
	refs := []gitread.Ref{{Kind: "branch", Name: "refs/heads/z", Time: 3}, {Kind: "branch", Name: "refs/heads/a", Time: 1}, {Kind: "branch", Name: "refs/heads/b", Time: 2}}
	favorite := bookmark.Bookmark{Kind: "branch", Target: refs[1].Name}
	unrelated := bookmark.Bookmark{Kind: "commit", Target: "commit"}
	stars := []bookmark.Bookmark{favorite, unrelated}
	index := refname.NewIndex(refs, nil)
	s := State{}.WithOrder(Branches, Order{Order: ByCommit, StarredFirst: true})
	first, replaced := ReferenceOrder(s, refs, index, stars, RefOrder{}, RefOrder{})
	if !replaced || first.At(0) != refs[1] || first.At(1) != refs[0] || first.At(2) != refs[2] || first.Lends(refs) || first.Lends(nil) {
		t.Fatal(first)
	}
	second, replaced := ReferenceOrder(s.WithFilter("z"), refs, index, stars, RefOrder{}, first)
	if replaced || first == second || !first.SharesSource(second) || !first.SharesSorted(second) {
		t.Fatal("equivalent presentation missed sharing")
	}
	before := slices.Clone(first.favoriteInputs)
	remapped := []bookmark.Bookmark{unrelated, favorite}
	remapped[1].Label = "changed"
	same, replaced := ReferenceOrder(s, refs, index, remapped, first, second)
	if replaced || first != same || !slices.Equal(first.favoriteInputs, before) {
		t.Fatal("ranking depended on order or mutated a snapshot")
	}
	stars[0] = unrelated
	different, replaced := ReferenceOrder(s, refs, index, stars, second, first)
	if !replaced || different.At(0) != refs[0] || different.SharesSorted(first) || first.At(0) != refs[1] || first.favoriteInputs[0] != favorite {
		t.Fatal("star order shared with another page")
	}
	byName, replaced := ReferenceOrder(State{}, refs, index, nil, first, different)
	if !replaced || byName.At(0) != refs[1] || byName.At(2) != refs[0] || refs[0].Name != "refs/heads/z" {
		t.Fatal(byName)
	}
	refs[0].OID = "changed"
	refreshed, replaced := ReferenceOrder(s, refs, refname.NewIndex(refs, nil), nil, different, RefOrder{})
	if !replaced || refreshed.At(0).OID != "changed" || first.At(1).OID != "" || different.At(0).OID != "" {
		t.Fatal("borrowed mutable refs")
	}
}

func TestSidebarRowsFoldGroupsAndDirectoriesWithoutChangingSource(t *testing.T) {
	refs := []gitread.Ref{
		{Kind: "remote", Name: "refs/remotes/team/topic/a"},
		{Kind: "tag", Name: "refs/tags/r1"},
		{Kind: "branch", Name: "refs/heads/z/another"},
		{Kind: "branch", Name: "refs/heads/z/group/name"},
		{Kind: "branch", Name: "refs/heads/a"},
		{Kind: "other", Name: "unrelated"},
		{Kind: "remote", Name: "refs/remotes/origin/main"},
	}
	input := Source{State: State{}.WithCollapsed(map[string]bool{}).WithOrder(Branches, Order{Order: ByName, FoldersFirst: true}), Working: true, Path: "/path", Included: map[string]bool{refs[3].Name: true}, Hidden: map[string]bool{refs[4].Name: true}, Worktrees: []gitread.Worktree{{Path: "/path", Branch: refs[4].Name, Head: "abc"}}, Stashes: []gitread.Ref{{Name: "stash@{0}", OID: "xyz"}}, Modules: []gitread.File{{Path: "lib", OID: "abcdef"}}, HashLength: 3}
	order, _ := ReferenceOrder(input.State, refs, refname.NewIndex(refs, nil), nil, RefOrder{}, RefOrder{})
	rows, state := input.Rows(order)
	byTarget := func(rows []Row, key string) Row {
		t.Helper()
		for _, r := range rows {
			if r.Target == key {
				return r
			}
		}
		t.Fatal("missing", key, rows)
		return Row{}
	}
	if rows[0].Kind != "working" || rows[0].Depth != 0 || byTarget(rows, "abc").Label != "HEAD · path · a" || byTarget(rows, "abcdef").Label != "lib @ abc" || byTarget(rows, "xyz").Kind != "stash" {
		t.Fatal(rows)
	}
	if !state.Closed("REMOTE / team") || input.State.Recorded("REMOTE / team") || !state.Closed("REMOTE / origin") || byTarget(rows, "REMOTE / team").Label != "▸ REMOTE / team  1" {
		t.Fatal("new remote defaults")
	}
	if r := byTarget(rows, Branches); !r.Header || r.Label != "▾ BRANCHES  3" {
		t.Fatal(r)
	}
	folder := byTarget(rows, "dir:BRANCHES:z")
	if !folder.Folder || folder.Depth != 1 || folder.Path != "z" || folder.Label != "▾ z" || folder.Group != Branches {
		t.Fatal(folder)
	}
	if leaf := byTarget(rows, refs[3].Name); leaf.Label != "✓ name" || leaf.Depth != 3 || leaf.Group != Branches {
		t.Fatal(leaf)
	}
	if byTarget(rows, refs[4].Name).Label != "隐藏 · a" || byTarget(rows, "refs/tags/r1").Depth != 1 {
		t.Fatal("reference markers")
	}
	if slices.Index(rows, folder) >= slices.Index(rows, byTarget(rows, refs[4].Name)) {
		t.Fatal("folders must precede leaves")
	}
	input.State = state.WithClosed(folder.Target, true).WithClosed("REMOTE / team", false)
	folded, _ := input.Rows(order)
	if byTarget(folded, folder.Target).Label != "▸ z" || slices.ContainsFunc(folded, func(r Row) bool { return r.Target == refs[3].Name }) || byTarget(folded, refs[0].Name).Label != "a" {
		t.Fatal(folded)
	}
	input.State = state.WithFilter("group/NAME")
	matches, _ := input.Rows(order)
	if len(matches) != 4 || matches[0].Target != Branches || matches[3].Target != refs[3].Name {
		t.Fatal(matches)
	}
	input.State = state.WithFilter("not-in-any-label")
	if empty, _ := input.Rows(order); empty != nil {
		t.Fatal("empty groups kept", empty)
	}
	input.State = State{}
	collapsed, _ := input.Rows(order)
	if byTarget(collapsed, Branches).Label != "▸ BRANCHES  3" || byTarget(collapsed, Tags).Label != "▸ TAGS  1" {
		t.Fatal(collapsed)
	}
}

func TestSavedOrdersAndVisibility(t *testing.T) {
	a := bookmark.Bookmark{Kind: "branch", Label: "Zulu", Target: "a"}
	b := bookmark.Bookmark{Kind: "tag", Label: "Alpha", Target: "b"}
	c := bookmark.Bookmark{Kind: "branch", Label: "Alpha", Target: "c"}
	in := Source{Stars: []bookmark.Bookmark{a, b, c}, Recent: []bookmark.Bookmark{c, b}, Worktrees: []gitread.Worktree{{Path: "/z/a"}, {Path: "/a/b"}, {Path: "/a/a"}}, Modules: []gitread.File{{Path: "z/a"}, {Path: "a/b"}, {Path: "a/a"}}, Path: "/a/b"}
	for _, tc := range []struct {
		order string
		want  []bookmark.Bookmark
	}{{Custom, []bookmark.Bookmark{a, b, c}}, {ByVisit, []bookmark.Bookmark{c, b, a}}, {ByName, []bookmark.Bookmark{b, c, a}}, {ByKind, []bookmark.Bookmark{c, a, b}}} {
		in.State = in.State.WithOrder(Favorites, Order{Order: tc.order})
		got := in.Bookmarks(Favorites)
		if !slices.Equal(got, tc.want) {
			t.Fatal(tc.order, got)
		}
		got[0].Label = "other"
		if in.Stars[0] != a {
			t.Fatal("borrowed favorites")
		}
	}
	in.Recent = []bookmark.Bookmark{{Kind: "commit", Target: "d", Label: "AA"}, a, b}
	in.State = in.State.WithOrder(Recent, Order{Order: ByVisit, StarredFirst: true})
	if got := in.Bookmarks(Recent); got[0] != a || got[1] != b || got[2].Target != "d" {
		t.Fatal(got)
	}
	for _, tc := range []struct {
		order       string
		first, last string
	}{{Unsorted, "/z/a", "/a/a"}, {ByName, "/a/a", "/a/b"}, {ByPath, "/a/a", "/z/a"}, {CurrentFirst, "/a/b", "/z/a"}} {
		in.State = in.State.WithOrder(Worktrees, Order{Order: tc.order})
		got := in.SortedWorktrees()
		if got[0].Path != tc.first || got[2].Path != tc.last || in.Worktrees[0].Path != "/z/a" {
			t.Fatal(tc.order, got)
		}
	}
	if in.SortedModules()[1].Path != "a/b" {
		t.Fatal("path order")
	}
	in.State = in.State.WithOrder(Submodules, Order{Order: ByName})
	if in.SortedModules()[1].Path != "z/a" || in.Modules[0].Path != "z/a" {
		t.Fatal("name order")
	}
	in.State = in.State.WithFilter("alPha")
	if !slices.Equal(in.VisibleStars(in.Stars), []int{1, 2}) {
		t.Fatal("case-insensitive labels")
	}
	in.Hidden = map[string]bool{"c": true}
	in.Included = map[string]bool{"a": true}
	in.Membership = Membership{}.WithVisible(map[string]bool{"b": true, "c": true})
	in.State = in.State.WithMode(References)
	if in.Allows("branch", "a") || in.Allows("commit", "b") || in.Allows("branch", "c") || !in.Allows("tag", "b") || !slices.Equal(in.VisibleStars(in.Stars), []int{1}) {
		t.Fatal("applied history membership")
	}
	in.State = in.State.WithMode(Selected)
	if in.Allows("branch", "a") {
		t.Fatal("fixed revision used live refs")
	}
	in.Dynamic = true
	if !in.Allows("branch", "a") || in.Allows("tag", "b") || in.Allows("commit", "a") {
		t.Fatal("selected only")
	}
	in.ReferenceMode = "all"
	if !in.Allows("tag", "b") || in.Allows("branch", "c") {
		t.Fatal("all excludes hidden refs")
	}
	in.State = in.State.WithMode(Hidden)
	if !in.Allows("branch", "c") || in.Allows("tag", "b") || in.Allows("commit", "c") {
		t.Fatal("hidden mode")
	}
	in.State = State{}.WithCollapsed(map[string]bool{})
	in.Stars = nil
	in.Modules = nil
	in.Worktrees = nil
	in.Recent = nil
	for i := range 17 {
		in.Recent = append(in.Recent, bookmark.Bookmark{Label: fmt.Sprint(i), Kind: "commit"})
	}
	rows, _ := in.Rows(RefOrder{})
	if len(rows) != 9 || !strings.HasSuffix(rows[0].Label, "  8") || rows[8].Label != "7" {
		t.Fatal(rows)
	}
}

func TestSidebarRowsRespectFilteringAcrossCollapsedReferenceGroups(t *testing.T) {
	refs := []gitread.Ref{
		{Kind: "branch", Name: "refs/heads/abc"}, {Kind: "branch", Name: "refs/heads/topic/x"}, {Kind: "branch", Name: "refs/heads/topic/z"},
		{Kind: "remote", Name: "refs/remotes/a/main"}, {Kind: "remote", Name: "refs/remotes/a/nested/entry"}, {Kind: "remote", Name: "refs/remotes/b/main"},
	}
	idx := refname.NewIndex(refs, nil)
	s := State{}.WithCollapsed(map[string]bool{Branches: true})
	in := Source{State: s, Stars: []bookmark.Bookmark{{Kind: "branch", Target: refs[1].Name, Label: "topic/x"}}, Recent: []bookmark.Bookmark{{Kind: "commit", Target: "a", Label: "A"}}, Worktrees: []gitread.Worktree{{Path: "/another"}}, Modules: []gitread.File{{Path: "x", OID: "a"}}}
	order, _ := ReferenceOrder(s, refs, idx, nil, RefOrder{}, RefOrder{})
	rows, _ := in.Rows(order)
	var headers, labels []string
	for _, v := range rows {
		if v.Header {
			headers = append(headers, v.Target)
		} else {
			labels = append(labels, v.Label)
		}
	}
	if !slices.Equal(headers, []string{Favorites, Recent, Worktrees, Branches, "REMOTE / a", "REMOTE / b", Submodules}) || !slices.Equal(labels, []string{"★ topic/x", "A", "another", "x @ "}) {
		t.Fatal(headers, labels)
	}
	in.State = s.WithMode(Selected)
	in.Dynamic = true
	in.Included = map[string]bool{refs[1].Name: true, refs[4].Name: true}
	rows, _ = in.Rows(order)
	if len(rows) != 4 || rows[0].Target != Favorites || rows[1].Target != refs[1].Name || rows[2].Label != "▸ BRANCHES  1" || rows[3].Label != "▸ REMOTE / a  1" {
		t.Fatal(rows)
	}
	in.State = s.WithFilter("main")
	rows, installed := in.Rows(order)
	if len(rows) != 4 || rows[0].Label != "▾ REMOTE / a  1" || rows[1].Label != "main" || rows[2].Label != "▾ REMOTE / b  1" || rows[3].Label != "main" || !installed.Collapsed()["REMOTE / b"] {
		t.Fatal(rows)
	}
	in.State = s.WithFilter("main").WithFilterCollapsed(map[string]bool{"REMOTE / a": true})
	rows, _ = in.Rows(order)
	if len(rows) != 3 || rows[0].Label != "▸ REMOTE / a  1" || rows[1].Target != "REMOTE / b" {
		t.Fatal(rows)
	}
	in.State = s.WithClosed(Branches, false)
	rows, _ = in.Rows(order)
	var branch []string
	for _, v := range rows {
		if v.Group == Branches {
			branch = append(branch, v.Label)
		}
	}
	if !slices.Equal(branch, []string{"abc", "▾ topic", "✓ x", "z"}) {
		t.Fatal(branch)
	}
}

func TestPublishedReferenceOrderExposesOnlyAValue(t *testing.T) {
	if reflect.TypeOf(ReferenceOrder).Out(0).Kind() != reflect.Struct {
		t.Fatal("reference order can be overwritten through the returned pointer")
	}
	refs := []gitread.Ref{{Kind: "tag", Name: "refs/tags/v1"}}
	order, _ := ReferenceOrder(State{}, refs, refname.NewIndex(refs, nil), nil, RefOrder{}, RefOrder{})
	cached := order
	order = RefOrder{}
	if order.Present() || !cached.Present() || cached.At(0) != refs[0] {
		t.Fatal("replacement cleared a published sort")
	}
}
