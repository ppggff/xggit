package graph

import (
	"fmt"
	"maps"
	"math/rand"
	"testing"

	"xggit/internal/gitread"
)

// Independent set-based reference, intentionally without the indexed scratch
// marks/incoming-edge optimization. Compare reused indexes over varied DAGs.
func referenceFold(cs []gitread.Commit, id string) map[string]bool {
	by := map[string]gitread.Commit{}
	for _, co := range cs {
		by[co.OID] = co
	}
	merge, ok := by[id]
	if !ok || len(merge.Parents) != 2 {
		return nil
	}
	main := map[string]bool{}
	stack := []string{merge.Parents[0]}
	for len(stack) > 0 {
		k := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if main[k] {
			continue
		}
		main[k] = true
		stack = append(stack, by[k].Parents...)
	}
	side := map[string]bool{}
	stack = append(stack, merge.Parents[1])
	for len(stack) > 0 {
		k := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if main[k] || side[k] {
			continue
		}
		co, ok := by[k]
		if !ok || len(co.Parents) == 0 {
			return nil
		}
		side[k] = true
		stack = append(stack, co.Parents...)
	}
	if len(side) == 0 {
		return nil
	}
	for _, co := range cs {
		if co.OID == id || side[co.OID] {
			continue
		}
		for _, p := range co.Parents {
			if side[p] {
				return nil
			}
		}
	}
	return side
}
func TestFoldIndexMatchesSetReferenceAcrossDAGs(t *testing.T) {
	random := rand.New(rand.NewSource(42))
	for sample := 0; sample < 100; sample++ {
		var cs []gitread.Commit
		for i := 0; i < 40; i++ {
			co := c(fmt.Sprint(i))
			if i < 39 {
				count := 1 + random.Intn(3)
				for j := 0; j < count; j++ {
					parent := fmt.Sprint(i + 1 + random.Intn(40-i))
					if random.Intn(12) == 0 {
						parent = "unknown"
					}
					co.Parents = append(co.Parents, parent)
				}
			}
			cs = append(cs, co)
		}
		index := NewFoldIndex(cs)
		for repeat := 0; repeat < 2; repeat++ {
			for _, co := range cs {
				want := referenceFold(cs, co.OID)
				if index.CanFold(co.OID) != (len(want) != 0) {
					t.Fatalf("sample %d commit %s eligibility differs from reference", sample, co.OID)
				}
				if got := index.Foldable(co.OID); !maps.Equal(got, want) {
					t.Fatalf("sample %d commit %s: %v != %v", sample, co.OID, got, want)
				}
			}
		}
	}
}

func TestFoldIndexKeepsOrderAndWindowBoundaries(t *testing.T) {
	// Repeated rows contribute their edges in encounter order, even when
	// another row separates them. The first parent must never be hidden.
	cs := []gitread.Commit{c("merge", "main"), c("side", "root"), c("merge", "side"), c("main", "root")}
	for i := range 64 {
		cs = append(cs, c(fmt.Sprint(i), fmt.Sprintf("outside-%d", i)))
	}
	idx := NewFoldIndex(cs)
	if got := idx.Foldable("merge"); !maps.Equal(got, map[string]bool{"side": true}) {
		t.Fatal("incorrect merge side at a common boundary", got)
	}
	if idx.Foldable("root") != nil || idx.Foldable("outside-63") != nil {
		t.Fatal("window boundary treated as a known merge")
	}
	// An additional child makes this side shared. The old index is immutable
	// with respect to the source slice and the result of a previous query.
	cs = append(cs, c("other", "side"))
	if got := NewFoldIndex(cs).Foldable("merge"); len(got) != 0 {
		t.Fatal("shared side is collapsible", got)
	}
	idx.generation = ^uint32(0) - 1
	if !idx.CanFold("merge") {
		t.Fatal("scratch marks survived generation rollover")
	}
	delete(idx.Foldable("merge"), "side")
	if !idx.Foldable("merge")["side"] {
		t.Fatal("a new window or the caller changed the previous index")
	}
}

func TestFoldIndexWithoutTwoParentCommits(t *testing.T) {
	for _, cs := range [][]gitread.Commit{nil, {c("only")}, {c("tip", "a", "b", "c"), c("a", "base"), c("base")}} {
		idx := NewFoldIndex(cs)
		if idx.Foldable("tip") != nil || len(idx.marks) != 0 || len(idx.frontier.rank) != 0 {
			t.Fatal("window without a two-parent merge kept traversal scratch")
		}
	}
}

func BenchmarkFoldIndex(b *testing.B) {
	const rows = 65536
	cs := make([]gitread.Commit, rows)
	for i := range cs {
		cs[i].OID = fmt.Sprintf("%040x", i+1)
	}
	for i := 0; i < rows-1; i++ {
		if i%128 == 0 {
			cs[i].Parents = []string{cs[i+2].OID, cs[i+1].OID}
		} else {
			cs[i].Parents = []string{cs[i+1].OID}
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		idx := NewFoldIndex(cs)
		for i := 0; i < len(cs); i += 128 {
			if !idx.CanFold(cs[i].OID) {
				b.Fatal("lost merge side", i)
			}
		}
	}
}
