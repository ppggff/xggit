package app

import (
	"fmt"
	"testing"
	"xggit/internal/feature/sidebar"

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
		p.sidebar = p.sidebar.WithCollapsed(nil)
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
			s.references = sidebar.ReferenceCache{}
			for _, p := range s.pages.All() {
				p.sidebarRefOrder = sidebarRefOrder{}
				p.sidebarRowsProjection = sidebar.Projection{}
			}
			a.cachedSidebarRows(s, nil)
			for _, p := range s.pages.All() {
				if a.pageSidebarState(s, p, s.referenceLookup()).Token == "" {
					b.Fatal("missing page token")
				}
			}
		}
	})
	b.Run("collapsed", func(b *testing.B) {
		a, s := sidebarScaleFixture(1)
		a.cachedSidebarRows(s, nil)
		b.ReportAllocs()
		for b.Loop() {
			s.current().sidebarRowsProjection = sidebar.Projection{}
			got := a.cachedSidebarRows(s, nil)
			groups := 0
			for _, row := range got.List().All() {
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
		p.sidebar = p.sidebar.WithCollapsed(map[string]bool{"REMOTE / origin": false})
		rows := a.cachedSidebarRows(s, nil).List()
		if rows.Len() < 2400 {
			b.Fatal(rows.Len())
		}
		p.sidebar = p.sidebar.WithCursor(sidebar.RowKey(rows.At(rows.Len() - 1)))
		b.ReportAllocs()
		for b.Loop() {
			state := a.pageSidebarState(s, p, s.referenceLookup())
			if state.Cursor != p.sidebar.Cursor() {
				b.Fatal("lost last item")
			}
		}
	})
}

func BenchmarkSidebarObservation(b *testing.B) {
	for _, n := range []int{1, 8, 20} {
		for _, count := range []int{2400, 12000} {
			b.Run(fmt.Sprintf("pages=%d/refs=%d", n, count), func(b *testing.B) {
				a, s := sidebarScaleFixture(n)
				for i := len(s.refs); i < count; i++ {
					s.refs = append(s.refs, gitread.Ref{Name: fmt.Sprintf("refs/tags/release-%05d", i), Kind: "tag", OID: fmt.Sprintf("%040x", i), Time: int64(i)})
				}
				got := a.observeState(observeTokenOnly)
				if len(got.Collections) != n {
					b.Fatal("page count")
				}
				b.ReportAllocs()
				for b.Loop() {
					if a.uiStateToken() != got.State.Token {
						b.Fatal("unstable state")
					}
				}
			})
		}
	}
}
