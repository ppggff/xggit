package app

import (
	"fmt"
	"testing"
	"xggit/internal/feature/pages"

	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/pagekind"
)

func BenchmarkPublishedHistoryProjection(b *testing.B) {
	for _, size := range []int{200, 78228} {
		cs := make([]gitread.Commit, size)
		for i := range cs {
			cs[i].OID = fmt.Sprintf("%040x", i+1)
			if i > 0 {
				cs[i-1].Parents = []string{cs[i].OID}
			}
		}
		for _, build := range []bool{false, true} {
			b.Run(fmt.Sprintf("rows=%d/build=%t", size, build), func(b *testing.B) {
				p := &page{historyPageState: historyPageState{timeline: history.State{}.WithCommits(cs).WithGraph(graph.BuildIndexed(cs, nil))}}
				b.ReportAllocs()
				for b.Loop() {
					if build {
						p.timeline = p.timeline.WithGraph(graph.BuildIndexed(cs, nil))
					}
					p.historyProjection = history.RowProjection{}
					if i, ok := historyProjection(p).Index().Lookup(cs[size-1].OID); !ok || i != size-1 {
						b.Fatal("lost last visible row")
					}
				}
			})
		}
	}
}

// Repeated list reads and relative movement borrow a published selection.
// Measure the table lookup only, without Git, transport or response encoding.
func BenchmarkDisplayedHistorySelection(b *testing.B) {
	const rows = 78000
	for _, n := range []int{2, rows} {
		b.Run(fmt.Sprintf("selected=%d", n), func(b *testing.B) {
			p := &page{pageState: pageState{State: pages.State{}.WithKind(pagekind.History)}}
			p.timeline = p.timeline.WithCommits(make([]gitread.Commit, rows))
			{
				nextCommits := p.timeline.Commits()
				var additions []string
				for i := range nextCommits {
					nextCommits[i].OID = fmt.Sprintf("%040x", i+1)
					if i < n {
						additions = append(additions, nextCommits[i].OID)
					}
				}
				p.timeline = p.timeline.WithCommits(nextCommits).AddingAll(additions)
			}

			p.timeline = p.timeline.WithGraph(graph.BuildIndexed(p.timeline.Commits(), nil))
			p.observationKeys()
			p.displayedHistory()
			b.ReportAllocs()
			for b.Loop() {
				table := p.displayedHistory()
				if !table.IsSelected(p.timeline.ID(1)) || table.AdjacentCommit(false) != p.timeline.ID(1) {
					b.Fatal("lost selection or adjacent row")
				}
			}
		})
	}
}
