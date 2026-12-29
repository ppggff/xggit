package app

import (
	"reflect"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/colors"
	"xggit/internal/feature/sidebar"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/navigationcommand"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestSidebarFolderPriorityPreservesSiblingSort(t *testing.T) {
	s := &session{pages: workspacenav.Of(&page{sidebar: sidebar.State{}.WithCollapsed(map[string]bool{})}), repo: &gitread.Repo{Common: "repo"}, refs: []gitread.Ref{
		{Name: "refs/heads/a", Kind: "branch", Time: 90},
		{Name: "refs/heads/z/old", Kind: "branch", Time: 10},
		{Name: "refs/heads/z/new", Kind: "branch", Time: 80},
		{Name: "refs/heads/b/one", Kind: "branch", Time: 20},
		{Name: "refs/heads/c", Kind: "branch", Time: 50},
	}}
	s.current().repo = s.repo
	a := &App{prefs: defaults()}
	for _, tc := range []struct {
		mode     string
		roots, z []string
	}{
		{"名称", []string{"a", "b", "c", "z"}, []string{"new", "old"}},
		{"最近提交", []string{"a", "z", "c", "b"}, []string{"new", "old"}},
		{"文件夹优先 · 名称", []string{"b", "z", "a", "c"}, []string{"new", "old"}},
		{"文件夹优先 · 最近提交", []string{"z", "b", "a", "c"}, []string{"new", "old"}},
	} {
		s.current().sidebar = s.current().sidebar.WithSort(tc.mode)
		var roots, z []string
		for _, r := range a.sideRows(s) {
			if r.Group != "BRANCHES" {
				continue
			}
			if r.Depth == 1 {
				roots = append(roots, r.DisplayLabel(english.Text(nil)))
			}
			if r.Depth == 2 && (r.Target == "refs/heads/z/new" || r.Target == "refs/heads/z/old") {
				z = append(z, r.Label)
			}
		}
		if !reflect.DeepEqual(roots, tc.roots) || !reflect.DeepEqual(z, tc.z) {
			t.Fatalf("%s roots=%v z=%v", tc.mode, roots, z)
		}
	}
}

func TestSidebarReferenceOrderReusesSessionCacheAndTracksInputs(t *testing.T) {
	a := &App{prefs: defaults()}
	s := &session{
		repo:  &gitread.Repo{Common: "repo"},
		pages: workspacenav.Of(&page{sidebar: sidebar.State{}.WithCollapsed(map[string]bool{}).WithOrders(map[string]sidebar.Order{})}),
		refs: []gitread.Ref{
			{Name: "refs/heads/z", Kind: "branch", OID: "old-z", Time: 2},
			{Name: "refs/heads/a", Kind: "branch", OID: "old-a", Time: 1},
		},
	}
	s.current().repo = s.repo
	check := func(name, wantFirst string, reused bool) {
		t.Helper()
		old := s.current().sidebarRefOrder
		a.sidebarRowsSnapshot(s)
		if (s.current().sidebarRefOrder == old) != reused || s.current().sidebarRefOrder.At(0).Name != wantFirst {
			t.Fatalf("%s: first = %s, reused = %t", name, s.current().sidebarRefOrder.At(0).Name, s.current().sidebarRefOrder == old)
		}
	}
	check("initial name sort", "refs/heads/a", false)
	s.current().sidebar = s.current().sidebar.WithFilter("z")
	s.current().sidebar = s.current().sidebar.WithClosed("BRANCHES", true)
	s.refs = append([]gitread.Ref(nil), s.refs...)
	check("filter, fold and identical refs refresh", "refs/heads/a", true)
	if s.refs[0].Name != "refs/heads/z" {
		t.Fatal("sorting mutated the original refs")
	}
	s.current().sidebar = s.current().sidebar.WithSort("最近提交")
	check("default sort changed", "refs/heads/z", false)
	s.refs[1].Time = 3
	s.refs[1].OID = "new-a"
	check("in-place ref update", "refs/heads/a", false)
	if s.current().sidebarRefOrder.At(0).OID != "new-a" {
		t.Fatal("updated order holds stale ref metadata")
	}
	s.current().sidebar = s.current().sidebar.WithOrder("BRANCHES", sidebar.Order{Order: "最近提交", StarredFirst: true})
	check("group enables favorite priority", "refs/heads/a", false)
	repo := s.repo.Identity()
	favorite := bookmark.Bookmark{Kind: "branch", Target: "refs/heads/z"}
	unrelated := bookmark.Bookmark{Kind: "commit", Target: "other"}
	a.prefs.Stars[repo] = []bookmark.Bookmark{favorite, unrelated}
	check("favorite moves matching ref first", "refs/heads/z", false)
	favorite.Label = "new label"
	a.prefs.Stars[repo] = []bookmark.Bookmark{unrelated, favorite}
	check("bookmark label and panel order do not change reference order", "refs/heads/z", true)
	a.prefs.Stars[repo] = []bookmark.Bookmark{unrelated}
	check("removing favorite restores recent order", "refs/heads/a", false)
	s.current().sidebar = s.current().sidebar.WithOrder("BRANCHES", sidebar.Order{Order: "名称"})
	check("group overrides default order", "refs/heads/a", false)
}

func TestSidebarGroupHoverExcludesGroupGap(t *testing.T) {
	s := &session{repo: &gitread.Repo{Common: "repo"}, refs: []gitread.Ref{{Name: "refs/heads/main", Kind: "branch"}}}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	if s.current() == nil {
		s.pages = workspacenav.Of(newPage(s.repo, "history", "history"))
	}
	s.current().sidebar = s.current().sidebar.WithCollapsed(map[string]bool{})
	a := &App{prefs: defaults()}
	theme := colors.Theme("accent-light")
	label := ""
	for _, r := range a.sideRows(s) {
		if r.Header && r.Target == "BRANCHES" {
			label = r.DisplayLabel(english.Text(nil))
		}
	}
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(theme); a.sidebar(c, s) }, 280, 500)
	r, ok := tt.Find(label)
	if !ok {
		t.Fatal("missing group")
	}
	tt.Move(r.X+10, r.Y+r.H/2)
	img := tt.Image()
	rows := 0
	for y := int(r.Y) - 15; y < int(r.Y+r.H)+15; y++ {
		if y < 0 || y >= 500 {
			continue
		}
		px := img.RGBAAt(140, y)
		if px.R == theme.SurfaceHover.R && px.G == theme.SurfaceHover.G && px.B == theme.SurfaceHover.B {
			rows++
		}
	}
	if rows != 22 {
		t.Fatalf("hover height %d, expected 22 without group gap; button=%v", rows, r)
	}
}

func TestSidebarDefaultSortMenuKeepsFolderPriority(t *testing.T) {
	a, s, p, tt := keyboardFixture(t)
	choose := func(item, order string, folders bool, want []string) {
		t.Helper()
		if err := tt.Click("侧栏选项"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("默认引用排序", item); err != nil {
			t.Fatal(err)
		}
		settleKeyboard(tt)
		v := a.UIState().Repositories[0].SidebarPreferences
		if v.Order != order || v.FoldersFirst != folders || p.files.Options() != (filelist.Options{}) {
			t.Fatal(item, v)
		}
		var frame sidebarFrame
		_ = ui.NewTester(func(c *ui.Context) { frame = a.sidebarProjection(c, s) }, 320, 600)
		menu := a.bindSidebarCommands(frame).Menu(navigationcommand.Target{Area: "options"})
		if len(menu.Items) != 2 {
			t.Fatal(menu)
		}
		choices := menu.Items[0].Children
		if len(choices) != 4 || choices[0].Checked != (order == "name") || choices[1].Checked != (order == "recent") || !choices[2].Separator || choices[3].Checked != folders {
			t.Fatal("unexpected default sort menu", choices)
		}
		got, _ := a.UICommandResult(a.commands.LatestID())
		if got.CommandID != "sidebar.configure" || got.Status != "completed" {
			t.Fatal(got)
		}
		after := sidebar.PreferencesFact.In(got.Receipts[0].Effects[0].After)
		if after.Order != order || after.FoldersFirst != folders || after.Sort != v.Sort {
			t.Fatal(after)
		}
		var rows []string
		for _, row := range a.sideRows(s) {
			if row.Group == "BRANCHES" && row.Depth == 1 {
				rows = append(rows, row.DisplayLabel(english.Text(nil)))
			}
		}
		if !reflect.DeepEqual(rows, want) {
			t.Fatal(item, rows)
		}
	}
	choose("文件夹优先", "name", true, []string{"topic", "main"})
	choose("最近提交", "recent", true, []string{"topic", "main"})
	choose("文件夹优先", "recent", false, []string{"main", "topic"})
	choose("名称", "name", false, []string{"main", "topic"})
}
