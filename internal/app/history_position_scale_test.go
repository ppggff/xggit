package app

import (
	"fmt"
	"testing"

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
				p := &page{commits: cs, graph: graph.BuildIndexed(cs, nil)}
				b.ReportAllocs()
				for b.Loop() {
					if build {
						p.graph = graph.BuildIndexed(cs, nil)
					}
					p.historyProjection = historyProjectionState{}
					if i, ok := historyProjection(p).index.Lookup(cs[size-1].OID); !ok || i != size-1 {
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
			p := &page{pageState: pageState{kind: pagekind.History}}
			p.commits = make([]gitread.Commit, rows)
			for i := range p.commits {
				p.commits[i].OID = fmt.Sprintf("%040x", i+1)
				if i < n {
					p.selected.Add(p.commits[i].OID)
				}
			}
			p.graph = graph.BuildIndexed(p.commits, nil)
			p.observation.fingerprints(p)
			p.displayedHistory()
			b.ReportAllocs()
			for b.Loop() {
				table := p.displayedHistory()
				if !table.isSelected(p.commits[1].OID) || table.adjacent(false) != p.commits[1].OID {
					b.Fatal("lost selection or adjacent row")
				}
			}
		})
	}
}
