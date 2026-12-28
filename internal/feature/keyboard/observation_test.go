package keyboard

import (
	"strings"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/pagekind"
)

func TestFocusIdentityFollowsTheMountedPageAndDocument(t *testing.T) {
	site := FocusSite{Source: "r", Epoch: 4}
	sidebar := site.Identity("sidebar", "key", nil, nil)
	if sidebar == "" || site.Identity("files", "key", nil, nil) != "" {
		t.Fatal("missing page")
	}
	site.HasPage, site.Page, site.Incarnation = true, "p", 9
	if site.Identity("sidebar-filter", "key", nil, nil) != sidebar {
		t.Fatal("sidebar followed the page")
	}
	doc := Content{Document: "d", File: 8, Detail: 6, Preview: 1}
	body := func() Content { return doc }
	id := site.Identity("content", "key", body, nil)
	expect := cmdkernel.Key(struct {
		Key, Source, Page, Document string
		Epoch, Incarnation          uint64
	}{"key", "r", "p", cmdkernel.Key(struct {
		Document     string
		File, Detail uint64
		Preview      int
	}{"d", 8, 6, 1}), 4, 9})
	if id != expect {
		t.Fatal("changed reader key")
	}
	doc.File++
	if id == site.Identity("content", "key", body, nil) {
		t.Fatal("replaced file")
	}
	row := SearchContext{Row: "3", File: "other", Seq: 10}
	search := func() SearchContext { return row }
	key := site.Identity("search-context", "key", nil, search)
	row.Row = "4"
	if key == site.Identity("search-context", "key", nil, search) {
		t.Fatal("replaced match")
	}
	page := site.Identity("files", "key", nil, nil)
	site.Incarnation++
	if page == site.Identity("files", "key", nil, nil) {
		t.Fatal("replacement page")
	}
	site.Epoch++
	if sidebar == site.Identity("sidebar", "key", nil, nil) {
		t.Fatal("replacement owner")
	}
}

func TestMountsAndRestoreRespectCoveredWorkspace(t *testing.T) {
	for _, tc := range []struct {
		kind    pagekind.Kind
		focused bool
		want    string
	}{
		{pagekind.History, false, "history files"}, {pagekind.History, true, "files"}, {pagekind.Blame, false, "files blame"}, {pagekind.Search, false, "files search-results search-context"},
	} {
		var got []string
		visible := VisibleComponents(false, false, true, true)
		if !visible.Log || !visible.Command || !visible.Sidebar(false, false) || visible.Sidebar(false, true) {
			t.Fatal(visible)
		}
		visible.PageTargets("p", tc.kind, tc.focused, func(key, kind string) {
			if !strings.HasPrefix(key, "page/p/") {
				t.Fatal(key)
			}
			got = append(got, kind)
		})
		if strings.Join(got, " ") != tc.want {
			t.Fatal(tc, got)
		}
	}
	v := VisibleComponents(false, true, false, false)
	if v.Workspace || v.Log || !v.Command || v.Sidebar(false, false) {
		t.Fatal(v)
	}
	v.PageTargets("p", pagekind.Search, false, nil)
	f := ObserveFocus(nil, "page/p/body")
	if f.Key != "" || f.Restorable(true, false) != "" || f.Restorable(false, true) != "" || f.Restorable(false, false) != f.Restoring {
		t.Fatal(f)
	}
	n := 0
	f = ObserveFocus(func() (string, string) { n++; return "key", "region" }, "global")
	if n != 1 || f.Key != "key" || f.Context != "region" || f.Restorable(true, true) != "global" {
		t.Fatal(f)
	}
}

func TestFocusReadinessSelectsOnlyTheDisplayedPreview(t *testing.T) {
	yes := func() bool { return true }
	p := PageFacts{ID: "p", Kind: pagekind.History, Commits: true, HasFiles: true, ContextReady: true}
	if v := (Place{}).WithPage(p, yes, nil); !v.Readable || v.Text != Diff || !v.Unchosen || !v.Context {
		t.Fatal(v)
	}
	p.Preview, p.HasChoice, p.Module, p.SearchBusy = 1, true, true, true
	if v := (Place{}).WithPage(p, nil, yes); v.Readable || v.Text != Source || v.Unchosen || v.Context {
		t.Fatal(v)
	}
	p.Preview = 2
	if v := (Place{Text: Source}).WithPage(p, nil, nil); v.Text != "" {
		t.Fatal(v)
	}
}
