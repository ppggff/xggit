package graph

import (
	"fmt"
	"slices"
	"testing"
	"xggit/internal/gitread"
)

// Exercise both storage widths without allocating billions of commits.
// Multiple merges cross checkpoints whose sizes change during the walk.
func TestGraphPathWidthsPreserveGeometryAndLineage(t *testing.T) {
	for _, lanes := range []int{1, 23, 259, 1100} {
		cs := make([]gitread.Commit, 6*lanes+checkpointRows*4)
		for i := range cs {
			cs[i].OID = fmt.Sprintf("%040x", i)
		}
		var links int
		for i := range cs {
			if i+lanes < len(cs) {
				cs[i].Parents = append(cs[i].Parents, cs[i+lanes].OID)
			}
			if i%29 == 1 && i+lanes+2 < len(cs) {
				cs[i].Parents = append(cs[i].Parents, cs[i+lanes+2].OID)
			}
			links += len(cs[i].Parents)
		}
		narrow := BuildPublished(cs, nil)
		wide := Layout{Rows: make([]Row, len(cs)), Lanes: 1, ordered: true, wide: &graphPaths[int]{}}
		for i := range cs {
			wide.Rows[i].Commit = &cs[i]
		}
		wide.wide.build(&wide, IndexRows(wide.Rows), links)
		if narrow.wide != nil || wide.Lanes != narrow.Lanes || wide.EdgeCapacity() != narrow.EdgeCapacity() || !slices.Equal(narrow.Rows, wide.Rows) || len(narrow.checkpoints) != len(wide.wide.checkpoints) {
			t.Fatal("row or frontier mismatch", lanes)
		}
		for i, cp := range narrow.checkpoints {
			other := wide.wide.checkpoints[i]
			if len(cp) != cap(cp) || len(other) != cap(other) || len(cp) != len(other) {
				t.Fatal("checkpoint aliases spare capacity", i)
			}
			for j, v := range cp {
				if int(v) != other[j] {
					t.Fatal("checkpoint points to a different path", i, j)
				}
			}
		}
		for k := -1; k <= links; k++ {
			a, b, ok := narrow.ParentLink(k)
			x, y, found := wide.ParentLink(k)
			if ok != found || a != x || b != y || ok != (k >= 0 && k < links) {
				t.Fatal("path", lanes, k)
			}
		}
		// Read in reverse, including the rows on either side of each checkpoint.
		for i := len(cs) - 1; i >= 0; i-- {
			if narrow.span(i) != wide.span(i) {
				t.Fatal("outgoing offset or width", lanes, i)
			}
			if lanes > 100 && i%checkpointRows > 1 && i%checkpointRows != checkpointRows-1 {
				continue
			}
			if narrow.EdgeCount(i) != wide.EdgeCount(i) {
				t.Fatal("edge count", lanes, i)
			}
			for j := range narrow.EdgeCount(i) {
				target, ok := narrow.OutgoingTarget(i, j)
				other, found := wide.OutgoingTarget(i, j)
				if narrow.Edge(i, j) != wide.Edge(i, j) || target != other || ok != found {
					t.Fatal("geometry", lanes, i, j)
				}
			}
		}
		a, b := narrow.OrderedLineage(cs), wide.OrderedLineage(cs)
		if a == nil || b == nil {
			t.Fatal("lost complete ancestry")
		}
		for _, cursor := range []int{0, len(cs) / 2, len(cs) - 1} {
			if !slices.Equal(a.Related(cursor), b.Related(cursor)) {
				t.Fatal("focus mismatch", lanes, cursor)
			}
		}
	}
}
