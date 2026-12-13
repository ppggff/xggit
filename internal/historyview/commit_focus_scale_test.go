package historyview

import (
	"fmt"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyrow"
)

func BenchmarkCommitFocusWindow(b *testing.B) {
	benchmarkCommitFocusWindow(b, false)
}

func BenchmarkIndexedCommitFocusWindow(b *testing.B) {
	benchmarkCommitFocusWindow(b, true)
}

func benchmarkCommitFocusWindow(b *testing.B, indexed bool) {
	for _, lanes := range []int{1, 24, 96} {
		cs := make([]gitread.Commit, 16384)
		flags := make([]uint8, len(cs))
		for i := range cs {
			cs[i].OID = fmt.Sprintf("%040x", i+1)
			cs[i].Message = "Keep the original title"
			flags[i] = uint8(1 + i%3)
		}
		for i := 0; i+lanes < len(cs); i++ {
			cs[i].Parents = []string{cs[i+lanes].OID}
			if lanes > 1 && i%17 == 0 && i+lanes+1 < len(cs) {
				cs[i].Parents = append(cs[i].Parents, cs[i+lanes+1].OID)
			}
		}
		var layout graph.Layout
		if indexed {
			layout = graph.BuildIndexed(cs, nil)
		} else {
			layout = graph.BuildPublished(cs, nil)
		}
		doc := historyrow.FromPublished(layout, layout.RowIndex(), nil, nil, nil, nil)
		base := NewCommitRows(doc, CommitStyle{Short: 8}, nil)
		for _, mount := range []bool{false, true} {
			b.Run(fmt.Sprintf("lanes=%d/mount=%t", lanes, mount), func(b *testing.B) {
				values := base.WithCommitFocus(flags)
				cursor := 128
				b.ReportAllocs()
				for b.Loop() {
					if mount {
						values = base.WithCommitFocus(flags)
					}
					for i := cursor; i < cursor+40; i++ {
						row := values.Row(i)
						if !row.FocusActive || len(row.Edges) == 0 {
							b.Fatal("missing visible focus")
						}
					}
					cursor += 40
					if cursor+40 >= len(cs)-128 {
						cursor = 128
					}
				}
			})
		}
	}
}
