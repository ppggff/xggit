package graph

import (
	"fmt"
	"maps"
	"math/rand"
	"slices"
	"testing"

	"xggit/internal/gitread"
)

func TestPublishedFoldIndexMatchesIndependentAncestry(t *testing.T) {
	rng := rand.New(rand.NewSource(603))
	for sample := range 72 {
		cs := make([]gitread.Commit, 80)
		for i := range cs {
			cs[i].OID = fmt.Sprint(i)
		}
		for i := 0; i+1 < len(cs); i++ {
			cs[i].Parents = []string{cs[i+1].OID}
			if i%9 == 0 && i+2 < len(cs) {
				cs[i].Parents = []string{cs[i+2].OID, cs[i+1].OID}
			} else if i%7 == 1 && i+3 < len(cs) {
				cs[i].Parents = append(cs[i].Parents, cs[i+2+rng.Intn(len(cs)-i-2)].OID)
			}
		}
		mode := sample % 4
		switch mode {
		case 1:
			cs[16].Parents = []string{"outside"}
			cs[32].Parents = []string{"outside", "second-outside"}
		case 2:
			rng.Shuffle(len(cs), func(i, j int) { cs[i], cs[j] = cs[j], cs[i] })
		case 3:
			cs[40].Parents = []string{cs[41].OID, cs[42].OID, cs[43].OID}
			cs[48].Shallow = true
		}
		layout := BuildIndexed(cs, nil)
		idx := layout.FoldIndex(cs)
		if idx.positions == nil || mode == 0 && (idx.complete == nil || idx.parents.nodes != nil || idx.children.nodes != nil) || mode == 1 && idx.complete != nil {
			t.Fatal("incorrect sharing mode", sample)
		}
		if idx.CanFold("outside") || idx.CanFold("missing") {
			t.Fatal("invented boundary merge")
		}
		for repeat := range 2 {
			if repeat == 1 {
				idx.generation = ^uint32(0) - 1
			}
			for _, i := range rng.Perm(len(cs)) {
				id := cs[i].OID
				want := referenceFold(cs, id)
				if got := idx.Foldable(id); !maps.Equal(got, want) || idx.CanFold(id) != (len(want) > 0) {
					t.Fatalf("sample %d commit %s fold=%v want=%v", sample, id, got, want)
				}
			}
		}
	}
}

func TestPublishedFoldIndexRejectsUnrelatedRowsAndParents(t *testing.T) {
	cs := []gitread.Commit{c("merge", "main", "side"), c("main", "root"), c("side", "root"), c("root")}
	original := BuildIndexed(cs, nil)
	f := original.FoldIndex(cs)
	if f.complete == nil || !f.CanFold("merge") {
		t.Fatal("expected a closed merge")
	}
	replaced := slices.Clone(cs)
	replaced[1].Parents = []string{"side"}
	other := original.FoldIndex(replaced)
	if other.positions != nil || other.CanFold("merge") {
		t.Fatal("same IDs with changed parent links borrowed old graph")
	}
	folded := BuildIndexed(cs, map[string]bool{"merge": true})
	if idx := folded.FoldIndex(cs); idx.positions != nil || !idx.CanFold("merge") {
		t.Fatal("folded graph hid full ancestry")
	}
	if idx := original.CloneRows().FoldIndex(cs); idx.positions != nil || !idx.CanFold("merge") {
		t.Fatal("detached rows borrowed original slots")
	}
	duplicate := []gitread.Commit{c("merge", "main"), c("side", "root"), c("merge", "side"), c("main", "root")}
	dups := BuildIndexed(duplicate, nil).FoldIndex(duplicate)
	if dups.positions != nil || !dups.Foldable("merge")["side"] {
		t.Fatal("duplicate IDs lost parent order")
	}
	if !f.CanFold("merge") {
		t.Fatal("later windows changed the original traversal")
	}
}

func TestAncestryFrontierKeepsMaximumRank(t *testing.T) {
	rng := rand.New(rand.NewSource(32))
	h := ancestryFrontier{rank: make([]int, 700)}
	queued := map[int]bool{}
	check := func() {
		t.Helper()
		top := h.pop()
		if !queued[top] {
			t.Fatal("unknown or duplicate row", top)
		}
		delete(queued, top)
		for row := range queued {
			if h.rank[row] > h.rank[top] {
				t.Fatal("out of order rank", row, top)
			}
		}
	}
	for i := range h.rank {
		h.rank[i] = rng.Intn(21)
		h.push(i)
		queued[i] = true
		if rng.Intn(2) == 0 {
			check()
		}
	}
	for len(queued) > 0 {
		check()
	}
	if len(h.nodes) != 0 {
		t.Fatal("rows left on the frontier")
	}
}
