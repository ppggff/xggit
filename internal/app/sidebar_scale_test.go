package app

import (
	"fmt"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func sidebarScaleFixture(tabs int) (*App, *session) {
	a := &App{prefs: defaults()}
	repo := &gitread.Repo{Path: "/bench", Common: "/bench/.git", Branch: "dev-0000", Head: fmt.Sprintf("%040x", 1)}
	s := &session{repo: repo}
	a.sessions = workspacenav.Of(s)
	for i := range tabs {
		p := newPage(repo, fmt.Sprint("tab ", i), "history")
		p.collapsed = nil
		s.pages.Append(p)
	}
	for i := range 400 {
		oid := fmt.Sprintf("%040x", i+1)
		name := fmt.Sprintf("dev-%04d", i)
		upstream := "refs/remotes/origin/" + name
		s.refs = append(s.refs, gitread.Ref{Name: "refs/heads/" + name, Kind: "branch", OID: oid, Upstream: upstream, Time: int64(i)}, gitread.Ref{Name: upstream, Kind: "remote", OID: oid, Time: int64(i)})
	}
	for i := range 1600 {
		s.refs = append(s.refs, gitread.Ref{Name: fmt.Sprintf("refs/tags/r%04d", i), Kind: "tag", OID: fmt.Sprintf("%040x", i+1), Time: int64(i)})
	}
	return a, s
}

func BenchmarkSidebarReferencePages(b *testing.B) {
	b.Run("eight-pages", func(b *testing.B) {
		a, s := sidebarScaleFixture(8)
		b.ReportAllocs()
		for b.Loop() {
			s.navigationReferences = navigationReferences{}
			for _, p := range s.pages.All() {
				p.sidebarRefOrder = nil
				p.sidebarRowsProjection = sidebarRowsProjection{}
			}
			a.cachedSidebarRows(s)
			for _, p := range s.pages.All() {
				if a.pageSidebarState(s, p).Token == "" {
					b.Fatal("missing page token")
				}
			}
		}
	})
	b.Run("collapsed", func(b *testing.B) {
		a, s := sidebarScaleFixture(1)
		a.cachedSidebarRows(s)
		b.ReportAllocs()
		for b.Loop() {
			s.current().sidebarRowsProjection = sidebarRowsProjection{}
			got := a.cachedSidebarRows(s)
			groups := 0
			for _, row := range got.rows {
				if row.Header {
					groups++
				} else if row.Kind != "working" {
					b.Fatal("unwanted row", row.Kind)
				}
			}
			if groups != 3 {
				b.Fatal("unexpected groups", groups)
			}
		}
	})
	b.Run("expanded-cursor", func(b *testing.B) {
		a, s := sidebarScaleFixture(1)
		p := s.current()
		p.collapsed = map[string]bool{"REMOTE / origin": false}
		rows := a.cachedSidebarRows(s).rows
		if len(rows) < 2400 {
			b.Fatal(len(rows))
		}
		p.sideCursorKey = sidebarRowKey(rows[len(rows)-1])
		b.ReportAllocs()
		for b.Loop() {
			state := a.pageSidebarState(s, p)
			if state.Cursor != p.sideCursorKey {
				b.Fatal("lost last item")
			}
		}
	})
}
