package app

import (
	"fmt"
	"reflect"
	"testing"

	"xggit/internal/bookmark"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
	"xggit/internal/navigationview"

	"github.com/egoist/mygo/ui"
)

func TestSidebarFrameRowsRefreshAndRelease(t *testing.T) {
	a, s := sidebarScaleFixture(2)
	a.refreshTheme()
	p := s.current()
	p.installPageState(p.WithID("main"))
	p.sidebar = p.sidebar.WithCollapsed(map[string]bool{"REMOTE / origin": false})
	other := s.pages.At(1)
	other.installPageState(other.WithID("other"))
	s.refs = s.refs[:20]
	s.worktrees = []gitread.Worktree{{Path: s.repo.Path, Head: s.repo.Head, Branch: s.refs[0].Name}}
	var v navigationview.Sidebar
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.colors.Theme())
		frame, _ := a.renderSidebar(c, s)
		v = frame.model.Values().Sidebar
		// Compare to building independently, including labels, row keys and markers.
		cached := a.navigationSidebarRows
		a.navigationSidebarRows = sidebar.FrameRows{}
		fresh := a.sidebarProjection(c, s)
		if !reflect.DeepEqual(frame.model.Values(), fresh.model.Values()) {
			t.Fatal("stale presentation")
		}
		a.navigationSidebarRows = cached
	}, 330, 540)
	tt.Frame()
	key, token := a.navigationSidebarRows.Key(), v.Token
	if key.Scene == "" || len(v.Rows) < 20 {
		t.Fatal("not mounted")
	}
	p.sidebar = p.sidebar.WithCursor(v.Rows[5].Key)
	p.sideReading = p.sideReading.Restored(p.sideReading.Position()).Revealing(5)
	tt.Frame()
	if a.navigationSidebarRows.Key() != key || v.Token == token || v.Cursor != 5 || v.CursorIsFallback || v.Reading.Version != p.sideReading.Version() || v.RevealIndex != 5 {
		t.Fatal("cursor or reading did not follow current frame")
	}
	p.sidebar = p.sidebar.WithCursor("removed")
	tt.Frame()
	if v.Cursor != 0 || !v.CursorIsFallback {
		t.Fatal("missing fallback")
	}
	p.sidebar = p.sidebar.WithCursor("")
	p.sidebar = p.sidebar.WithFilter("dev-00")
	tt.Frame()
	p.sidebar = p.sidebar.WithFilter("")
	p.timeline = p.timeline.WithHidden(map[string]bool{s.refs[0].Name: true})
	tt.Frame()
	p.timeline = p.timeline.WithIncluded(map[string]bool{s.refs[2].Name: true})
	tt.Frame()
	a.prefs.Stars[s.repo.Identity()] = []bookmark.Bookmark{{Kind: "branch", Target: s.refs[2].Name, Label: "favorite"}}
	tt.Frame()
	p.sidebar = p.sidebar.WithOrders(map[string]sidebar.Order{"BRANCHES": {Order: "名称", StarredFirst: true}})
	tt.Frame()
	p.sidebar = p.sidebar.WithClosed("BRANCHES", true)
	tt.Frame()
	p.sidebar = p.sidebar.WithClosed("BRANCHES", false)
	s.refs[2].Name = "refs/heads/changed"
	tt.Frame()
	// A page may be looking at another worktree. The live HEAD marker is
	// still derived from its owning session.
	p.repo = &gitread.Repo{Path: "/other", Common: s.repo.Common, Head: s.repo.Head}
	tt.Frame()
	prior := a.navigationSidebarRows.Key()
	s.repo.Branch = "changed"
	tt.Frame()
	if a.navigationSidebarRows.Key() == prior {
		t.Fatal("missed owner branch")
	}
	s.repo.Path = "/moved"
	tt.Frame()
	tt.SetLocale("en")
	tt.Frame()
	tt.SetLocale("zh-Hans")
	tt.Frame()
	s.pages.Select(other)
	tt.Frame()
	s.pages.Select(p)
	tt.Frame()
	if v.Scene == key.Scene {
		t.Fatal("old scene restored after switching pages")
	}
	a.prefs.SidebarHidden = true
	a.releaseAbsentNavigationComponents()
	if !reflect.DeepEqual(a.navigationSidebarRows, sidebar.FrameRows{}) || a.navigationSidebarScene != "" {
		t.Fatal("hidden sidebar retained rows")
	}
}

func BenchmarkSidebarChanges(b *testing.B) {
	for _, shape := range []string{"flat", "tree"} {
		for _, mode := range []string{"fixed", "cursor", "filter", "branch", "install"} {
			b.Run(fmt.Sprintf("%s/%s", shape, mode), func(b *testing.B) {
				a, s := sidebarRebuildFixture(shape)
				a.prefs.OperationsDisabled = true
				a.refreshTheme()
				p := s.current()
				p.installPageState(p.WithID("primary"))
				keys := make([]string, 0)
				for _, r := range a.sideRows(s) {
					keys = append(keys, sidebar.RowKey(r))
				}
				length := 0
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetTheme(a.colors.Theme())
					f, _ := a.renderSidebar(c, s)
					length = f.sidebarRows.Len()
				}, 340, 690)
				tt.Frame()
				if length < 2400 {
					b.Fatal(length)
				}
				i := 0
				b.ReportAllocs()
				for b.Loop() {
					i++
					switch mode {
					case "cursor":
						p.sidebar = p.sidebar.WithCursor(keys[i%len(keys)])
					case "filter":
						p.sidebar = p.sidebar.WithFilter([]string{"dev", "0"}[i%2])
					case "branch":
						s.repo.Branch = []string{"dev-0001", "dev-0012"}[i%2]
					case "install":
						p.sideReading = p.sideReading.Restored(p.sideReading.Position()).Revealing(i % 50)
					}
					tt.Frame()
				}
			})
		}
	}
}

func TestSidebarFrameDuplicateRowKeysKeepLastOutline(t *testing.T) {
	a, s := sidebarScaleFixture(1)
	p := s.current()
	p.sidebar = p.sidebar.WithCollapsed(map[string]bool{})
	b := bookmark.Bookmark{Kind: "branch", Target: s.refs[0].Name, Label: "duplicate"}
	a.prefs.Stars[s.repo.Identity()] = []bookmark.Bookmark{b, b}
	var v navigationview.Sidebar
	tt := ui.NewTester(func(c *ui.Context) { v = a.sidebarProjection(c, s).model.Values().Sidebar }, 320, 600)
	var matches []int
	for i, row := range v.Rows {
		if row.Label == b.Label {
			matches = append(matches, i)
		}
	}
	if len(matches) != 2 {
		t.Fatal("missing duplicate fixture", matches)
	}
	p.sidebar = p.sidebar.WithCursor(v.Rows[matches[0]].Key)
	tt.Frame()
	if v.Cursor != matches[1] || v.CursorIsFallback {
		t.Fatal("changed duplicate outline")
	}
}
