package app

import (
	"fmt"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/pagekind"
	"xggit/internal/workspacenav"
)

func commandJobWindow(repos, pages int) *App {
	a := navFixture()
	sessions := make([]*session, 0, repos)
	for i := range repos {
		s := navFixture().current()
		s.repo.Path = fmt.Sprintf("/r/%d", i)
		for n := 1; n < pages; n++ {
			s.pages.Append(newPage(s.repo, "history", pagekind.History))
		}
		sessions = append(sessions, s)
	}
	a.sessions = workspacenav.Of(sessions...)
	return a
}

// Cancel controls look up a single slot even when it is currently idle.
// Snapshotting all jobs remains necessary for status and retirement.
func BenchmarkCommandJobProjection(b *testing.B) {
	for _, window := range []struct{ repos, pages int }{{1, 1}, {8, 20}} {
		b.Run(fmt.Sprintf("%dx%d", window.repos, window.pages), func(b *testing.B) {
			a := commandJobWindow(window.repos, window.pages)
			refs := a.commandJobRefs()
			slots := []*cmdexec.Slot{refs[0].job, refs[len(refs)/2].job, refs[len(refs)-1].job, {}}
			b.Run("lookup", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					if a.jobCancelRequest(slots[i%len(slots)]) != nil {
						b.Fatal("idle slot acquired action")
					}
				}
			})
			b.Run("snapshot", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if got := a.commandJobRefs(); len(got) != len(refs) || got[len(got)-1] != refs[len(refs)-1] {
						b.Fatal("job order changed")
					}
				}
			})
		})
	}
}
