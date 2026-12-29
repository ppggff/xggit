package sidebar

import (
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/gitread"
	"xggit/internal/navigationview"
)

func TestVisibleFrameFollowsLastDuplicateButCommandsUseFirst(t *testing.T) {
	ref := Row{Kind: "branch", Target: "refs/heads/main", Label: "main"}
	r := &gitread.Repo{Path: "/repo", Branch: "main"}
	tree := Row{Kind: "worktree", Path: r.Path, Target: "main"}
	p := Projection{key: "x", rows: []Row{ref, {Header: true, Target: Branches}, tree, ref}, labelFocus: map[int]int{0: 4}}
	c := FrameRows{}
	hits := 0
	in := Appearance{Owner: r, Page: r, State: State{}.WithOrder(Branches, Order{Order: "名称"}).WithCursor(RowKey(ref)),
		Stars: []bookmark.Bookmark{ref.Bookmark()}}
	paint := Decoration{Text: func(s string) string { return s },
		Includes: func(string) bool { hits++; return true }, Excludes: func(string) bool { return true }}
	show := func(token string) navigationview.Sidebar {
		m := c.Model(p, navigationview.Sidebar{Scene: "s", Token: token}, in, paint, func(v navigationview.Sidebar) navigationview.Snapshot {
			return navigationview.New(navigationview.Values{Sidebar: v}, nil, nil)
		})
		return m.Values().Sidebar
	}
	v := show("old")
	if v.Cursor != 3 || v.CursorIsFallback || p.List().CursorIndex(in.State.Cursor()) != 0 || v.Rows[0].LabelFocus != 4 || hits != 2 || c.Key().Scene != "s" {
		t.Fatal(v.Cursor, hits)
	}
	for _, k := range []navigationview.SidebarSlot{navigationview.SidebarSelection, navigationview.SidebarVisibility, navigationview.SidebarFavorite} {
		if v.Rows[0].Markers[k].Text == "" {
			t.Fatal("missing marker", k)
		}
	}
	if v.Rows[2].Markers[navigationview.SidebarSelection].Text == "" {
		t.Fatal("worktree lost")
	}
	in.State = in.State.WithCursor("gone")
	v = show("new")
	if v.Token != "new" || !v.CursorIsFallback || v.Cursor != 0 || hits != 2 || len(v.Rows) != 4 {
		t.Fatal("cached old cursor or lost rows")
	}
	in.State = in.State.WithMode(Hidden)
	p.key = "y"
	p.rows = nil
	if v = show("other"); len(v.Rows) != 0 || v.Cursor != -1 || v.Empty != "没有手动隐藏的引用" {
		t.Fatal(v)
	}
}
