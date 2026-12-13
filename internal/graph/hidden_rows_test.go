package graph

import (
	"fmt"
	"math"
	"testing"

	"xggit/internal/gitread"
)

func foldCountHistory(n int) []gitread.Commit {
	cs := make([]gitread.Commit, 3*n+1)
	for i := range cs {
		cs[i].OID = fmt.Sprintf("%040x", i+1)
	}
	for i := 0; i < 3*n; i += 3 {
		cs[i].Parents = []string{cs[i+1].OID, cs[i+2].OID}
		cs[i+1].Parents = []string{cs[i+3].OID}
		cs[i+2].Parents = []string{cs[i+3].OID}
	}
	return cs
}

func TestHiddenCountsFollowVisibleRowsAcrossSparseAndDenseFolds(t *testing.T) {
	// 73 commits with eight folds leave 65 visible rows. The next
	// fold crosses the sparse threshold while shrinking the window.
	cs := foldCountHistory(24)
	for _, n := range []int{0, 1, 8, 9, 24} {
		folds := map[string]bool{cs[1].OID: true, "not-in-graph": true}
		for i := range n {
			folds[cs[3*(i*24/n)].OID] = true
		}
		l := BuildIndexed(cs, folds)
		if len(l.Rows) != len(cs)-n {
			t.Fatal(n, len(l.Rows))
		}
		if n == 0 && l.hidden != nil || n > 0 && (l.hidden == nil || (l.hidden.dense == nil) != (n <= 8)) {
			t.Fatal("unexpected count storage", n)
		}
		clear(folds)
		got := 0
		clone := l.CloneRows()
		for i, r := range l.Rows {
			want := 0
			if len(r.Commit.Parents) == 2 {
				if _, ok := l.positions.Lookup(r.Commit.Parents[1]); !ok {
					want = 1
				}
			}
			if l.HiddenCount(i) != want || clone.HiddenCount(i) != want {
				t.Fatal("mismatched hidden count", n, i)
			}
			got += want
		}
		if got != n {
			t.Fatal("lost fold", got, n)
		}
		full := BuildIndexed(cs, nil)
		if full.hidden != nil || full.HiddenCount(0) != 0 {
			t.Fatal("unfolded retained counts")
		}
	}
	for _, n := range []int{1, 9} {
		h := newHiddenRows(64, n)
		h.set(63, math.MaxInt)
		l := Layout{hidden: h}
		if l.HiddenCount(63) != math.MaxInt || l.HiddenCount(62) != 0 {
			t.Fatal("narrowed hidden count")
		}
	}
}

func BenchmarkFoldCounts(b *testing.B) {
	const groups = 12000
	cs := foldCountHistory(groups)
	for _, n := range []int{0, 1, 12, 3000, groups} {
		folds := map[string]bool{}
		for i := range n {
			folds[cs[3*(i*groups/n)].OID] = true
		}
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				l := BuildIndexed(cs, folds)
				if len(l.Rows) != len(cs)-n {
					b.Fatal(len(l.Rows))
				}
			}
		})
	}
}
