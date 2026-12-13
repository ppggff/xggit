package app

import (
	"fmt"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/graph"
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
