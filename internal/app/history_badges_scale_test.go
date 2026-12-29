package app

import (
	"fmt"
	"testing"
	"xggit/internal/feature/sidebar"

	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyrow"
	"xggit/internal/refname"
)

func referenceBadgeDocument(n int) historyrow.Document {
	c := make([]gitread.Commit, n)
	for i := range c {
		c[i].OID = fmt.Sprintf("%040x", i+1)
	}
	layout := graph.BuildPublished(c, nil)
	return historyrow.FromPublished(layout, graph.IndexRows(layout.Rows), nil, nil, nil, nil)
}

func BenchmarkHistoryReferenceBadges(b *testing.B) {
	for _, tc := range []struct {
		name string
		rows int
		cold bool
	}{
		{"full", 1600, false}, {"first-window", 200, false}, {"menu", 1, false}, {"new-refs", 1600, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			_, s := sidebarScaleFixture(1)
			doc := referenceBadgeDocument(tc.rows)
			oid := doc.OID(0)
			s.referenceLookup()
			b.ReportAllocs()
			for b.Loop() {
				if tc.cold {
					s.references = sidebar.ReferenceCache{}
					s.referenceLookup()
				}
				var row []refname.Badge
				if tc.rows == 1 {
					row = commitRowBadges(s, oid)
				} else {
					row = visibleCommitBadges(s, doc)[oid]
				}
				if len(row) != 3 || row[0].Label != "HEAD" || row[1].Upstream == "" {
					b.Fatal("incorrect tracking and HEAD", row)
				}
			}
		})
	}
}
