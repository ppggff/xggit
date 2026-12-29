package sidebar

import (
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/gitread"
	"xggit/internal/navigationcommand"
	"xggit/internal/navigationview"
	"xggit/internal/refname"
)

func TestReferenceMenuUsesOpeningScopeAndOriginalAddresses(t *testing.T) {
	s := State{}.WithOrder(Branches, Order{Order: "名称"})
	branch := Row{Kind: "branch", Target: "refs/heads/feature", Group: Favorites, Label: "★ feature"}
	tag := Row{Kind: "tag", Target: "refs/tags/v1"}
	stars := []bookmark.Bookmark{branch.Bookmark()}
	args := map[string]MenuInput{}
	m := MenuBuilder{
		ReferenceActions: ReferenceActions{Stars: stars, Dynamic: true, HasPrimary: true, Worktree: "root", Refs: []gitread.Ref{
			{Name: branch.Target, OID: "loc"}, {Name: tag.Target, OID: "peeled", ObjectOID: "tag-object"}},
			Decoration: Decoration{Text: func(s string) string { return s }, Includes: func(string) bool { return true }, Excludes: func(string) bool { return true }}},
		Page:     MenuPage{Present: true, Required: func(id, kind, panel string) bool { return id != "favorite.move" }},
		PagePath: "other", Order: s.Order, GroupOrder: s.Group, ReferenceMode: "all",
		ScopeValues: func() (map[string]bool, map[string]bool) {
			return map[string]bool{"a": true}, map[string]bool{"b": true}
		},
		FavoritesSource: func() Source { return Source{Stars: stars, State: s} },
		Copy:            func(kind, target string) (string, error) { return kind + target, nil },
		Register: func(label, id string, v MenuInput, disabled, checked, repo, page bool) navigationview.MenuItem {
			if repo != (id != "layout.panel") || page != (id != "favorite.move") || v.Repository != "" || v.Page != "" {
				t.Fatal("bad address", id, v)
			}
			args[id] = v
			return navigationview.MenuItem{Key: id, Label: label, Disabled: disabled, Checked: checked}
		},
	}
	if m.Page.Needs("tag.open", "explicit", "", "") {
		t.Fatal("explicit target overridden")
	}
	proj := navigationview.New(navigationview.Values{Sidebar: navigationview.Sidebar{Sorts: []navigationview.Choice{{ID: "sort"}}, Modes: []navigationview.Choice{{ID: "mode"}}}}, nil, nil)
	opening := Opening{Frame: "frame", MenuToken: "menu", Admission: 1, Sequence: 2}
	describe := func(area string, row Row) (navigationcommand.Description, bool) {
		return m.Describe(opening, navigationcommand.Target{Area: area}, proj, func() (Row, bool) { return row, row.Target != "" })
	}
	for _, area := range []string{"layout", "scope", "options", "row"} {
		menu, ok := describe(area, Row{Header: true, Target: Branches})
		if !ok || len(menu.Items) == 0 || menu.Scope == "" {
			t.Fatal(area)
		}
	}
	if _, ok := describe("bad", branch); ok {
		t.Fatal("area")
	}
	if _, ok := describe("row", Row{}); ok {
		t.Fatal("missing row")
	}
	if len(m.GroupSort("STASHES")) != 1 || !m.GroupSort("STASHES")[0].Disabled {
		t.Fatal("stash sort")
	}
	m.Fixed = true
	if scope := m.Scope(); len(scope) != 1 || !scope[0].Disabled {
		t.Fatal("fixed scope")
	}
	m.Fixed = false
	menu, ok := describe("row", branch)
	if !ok || args["history.locate"].Revision != "loc" || args["history.locate"].Worktree != "other" || *args["favorite.set"].Enabled || args["history.scope"].Mode != "restore" {
		t.Fatal(args)
	}
	if !menu.Items[0].Children[0].Disabled || EnabledItem(menu.Items, "favorite.move") {
		t.Fatal("only favorite was movable")
	}
	c := Choice{Kind: navigationview.SidebarMenu, Source: "menu", Scope: menu.Scope, Target: "history.locate"}
	if !c.Matches(menu, func() bool { return true }) || c.Matches(menu, func() bool { return false }) {
		t.Fatal(c)
	}
	opening.Admission++
	late, _ := describe("row", branch)
	if c.Matches(late, nil) {
		t.Fatal("reused another opening")
	}
	if EnabledItem([]navigationview.MenuItem{{Disabled: true, Children: menu.Items}}, c.Target) {
		t.Fatal("disabled ancestor")
	}
	describe("row", tag)
	if args["tag.open"].Revision != "tag-object" || args["history.locate"].Revision != "peeled" {
		t.Fatal("tag object confused with commit")
	}
	work := Row{Kind: "worktree", Path: "root", Target: "head"}
	describe("row", work)
	if args["worktree.activate"].Path != "root" || args["clipboard.copy"].Kind != "worktree-path" {
		t.Fatal("worktree")
	}
	if v := BadgeItems(refname.Badge{Kind: branch.Kind, Target: branch.Target, Label: "here", Upstream: "refs/remotes/o/x"}, m.Reference); len(v) != 2 || v[0].Label != "here" {
		t.Fatal("upstream")
	}
	if len(BadgeItems(refname.Badge{Kind: branch.Kind, Target: branch.Target}, m.Reference)) == 0 {
		t.Fatal("local badge")
	}
	all := m.Quick(branch)
	if len(all) != 3 || len(m.Quick(work)) != 1 || len(m.Quick(Row{Kind: "submodule", Target: "skip"})) != 0 {
		t.Fatal(all)
	}
	button := Choice{Kind: navigationview.SidebarQuick, Source: "button", Target: all[2].View.Key}
	if got, ok := button.Quick(func() (Row, bool) { return branch, true }, m.Quick); !ok || got.Command != "favorite.set" {
		t.Fatal(got, ok)
	}
	if _, ok := button.Quick(func() (Row, bool) { return work, true }, m.Quick); ok {
		t.Fatal("wrong row")
	}
}
