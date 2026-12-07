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
				if got, want := index.Foldable(co.OID), referenceFold(cs, co.OID); !maps.Equal(got, want) {
					t.Fatalf("sample %d commit %s: %v != %v", sample, co.OID, got, want)
				}
			}
		}
	}
}
