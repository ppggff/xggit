package graph

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"
	"xggit/internal/gitread"
)

func BenchmarkWideHistoryLayout(b *testing.B) {
	const lanes = 24
	cs := make([]gitread.Commit, 16384)
	for i := range cs {
		cs[i].OID = fmt.Sprintf("%040x", i+1)
		if i+lanes < len(cs) {
			cs[i].Parents = []string{fmt.Sprintf("%040x", i+lanes+1)}
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		layout := Build(cs, nil)
		if layout.Lanes != lanes || len(layout.Rows) != len(cs) {
			b.Fatal("unexpected layout")
		}
	}
}

func TestWideNestedLayoutsMatchReference(t *testing.T) {
	random := rand.New(rand.NewSource(731))
	for sample := 0; sample < 80; sample++ {
		var cs []gitread.Commit
		for i := 0; i < 180; i++ {
			co := c(fmt.Sprint(i))
			if i < 179 {
				used := map[string]bool{}
				for j := 0; j < 1+random.Intn(4); j++ {
					id := fmt.Sprint(i + 1 + random.Intn(180-i))
					if !used[id] {
						co.Parents = append(co.Parents, id)
						used[id] = true
					}
				}
			}
			cs = append(cs, co)
		}
		for _, end := range []int{70, len(cs)} {
			window := cs[:end]
			folds := map[string]bool{}
			for _, co := range window {
				if random.Intn(3) == 0 {
					folds[co.OID] = true
				}
			}
			for _, choice := range []map[string]bool{nil, folds} {
				got, want := expandedLayout(Build(window, choice)), referenceLayout(window, choice)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("geometry changed sample=%d end=%d folded=%v", sample, end, len(choice) > 0)
				}
			}
		}
	}
}

func TestNestedFoldAndPaginationBoundary(t *testing.T) {
	cs := []gitread.Commit{c("outer", "main", "inner"), c("inner", "side-main", "side-tip"), c("side-tip", "base"), c("side-main", "base"), c("main", "base"), c("base")}
	if got := Foldable(cs[:3], "outer"); len(got) != 0 {
		t.Fatal("unknown side ancestors folded", got)
	}
	if got := Foldable(cs, "outer"); len(got) != 3 {
		t.Fatal("closed nested side not foldable", got)
	}
	both := Build(cs, map[string]bool{"outer": true, "inner": true})
	if len(both.Rows) != 3 || both.Rows[0].Hidden != 3 {
		t.Fatal("nested folds double-counted hidden commits", both)
	}
	inner := Build(cs, map[string]bool{"inner": true})
	if len(inner.Rows) != 5 || inner.Rows[1].Hidden != 1 {
		t.Fatal("inner fold did not preserve outer branch", inner)
	}
	// A second visible tip reuses the inner side; neither enclosing fold may hide it.
	shared := append([]gitread.Commit{c("other-tip", "side-tip")}, cs...)
	for _, id := range []string{"outer", "inner"} {
		if len(Foldable(shared, id)) != 0 {
			t.Fatal("shared nested history folded", id)
		}
	}
	// Appending pages changes the boundary from unknown to closed without changing order.
	expanded := Build(cs, nil)
	for i, row := range expanded.Rows {
		if row.Commit.OID != cs[i].OID {
			t.Fatal("order changed")
		}
	}
}
