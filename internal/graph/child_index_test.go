package graph

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"

	"xggit/internal/gitread"
)

func TestLayoutChildIndexMatchesFirstRelatedLink(t *testing.T) {
	rng := rand.New(rand.NewSource(319))
	for sample := range 60 {
		commits := make([]gitread.Commit, 240)
		folds := map[string]bool{}
		for i := range commits {
			c := &commits[i]
			c.OID = fmt.Sprint(i)
			if i+1 < len(commits) {
				c.Parents = []string{fmt.Sprint(i + 1)}
			}
			if i%13 == 1 {
				c.Parents = append(c.Parents, fmt.Sprint(i+1+rng.Intn(len(commits)-i)))
				if sample%3 == 1 {
					folds[c.OID] = true
				}
			}
		}
		// Include a repeated parent, a missing parent and a duplicate OID.
		commits[9].Parents = []string{"17", "17", "missing"}
		if sample%2 == 1 {
			commits[14].OID = commits[20].OID
			rng.Shuffle(len(commits), func(i, j int) { commits[i], commits[j] = commits[j], commits[i] })
		}
		l := BuildPublished(commits, folds)
		if !l.HasChildIndex() {
			t.Fatal("missing bounded child index", sample)
		}
		idx := IndexRows(l.Rows)
		for i := range l.Rows {
			for j := range l.EdgeCount(i) {
				e, target := l.EdgeWithTarget(i, j)
				row, ok := idx.Lookup(e.Target)
				if !ok || target != row || e != l.Edge(i, j) {
					t.Fatal("edge target changed", sample, i, j)
				}
			}
		}
		for _, n := range []int{0, 1, len(l.Rows) / 2, len(l.Rows), len(l.Rows) + 5} {
			flags := make([]uint8, n)
			for i := range flags {
				flags[i] = uint8(rng.Intn(8))
			}
			before := slices.Clone(flags)
			want := make([]int, n)
			for i := 0; ; i++ {
				child, parent, ok := l.ParentLink(i)
				if !ok {
					break
				}
				if child < n && parent < n && want[parent] == 0 && flags[child]&flags[parent]&3 != 0 {
					want[parent] = child + 1
				}
			}
			for i, expected := range want {
				if got := l.FirstRelatedChild(i, flags); got != expected {
					t.Fatal(sample, i, n, got, expected)
				}
			}
			if l.FirstRelatedChild(-1, flags) != 0 || l.FirstRelatedChild(n, flags) != 0 || !slices.Equal(flags, before) {
				t.Fatal("invalid parent or changed input")
			}
		}
	}
}

func TestLayoutChildIndexBudgetFallsBackWithoutDroppingLinks(t *testing.T) {
	for _, tc := range []struct {
		name           string
		children       int
		dense, indexed bool
	}{
		{"at-limit", maxExtraChildren + 1, false, true},
		{"per-parent", maxExtraChildren + 2, false, false},
		{"many-parents", 0, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			commits := make([]gitread.Commit, 220)
			for i := range commits {
				commits[i].OID = fmt.Sprint(i)
				if i < tc.children {
					commits[i].Parents = []string{"219"}
				}
				if tc.dense && i+2 < len(commits) {
					commits[i].Parents = []string{fmt.Sprint(i + 1), fmt.Sprint(i + 2)}
				}
			}
			got := BuildPublished(commits, nil)
			if got.HasChildIndex() != tc.indexed || !tc.indexed && got.otherChildren != nil {
				t.Fatal("child links exceeded budget or were discarded too soon")
			}
			count := 0
			for i, c := range commits {
				for _, parent := range c.Parents {
					from, to, ok := got.ParentLink(count)
					if !ok || from != i || commits[to].OID != parent {
						t.Fatal("lost forward link", count)
					}
					count++
				}
			}
			flags := make([]uint8, len(commits))
			flags[2], flags[40], flags[219] = 1, 1, 1
			if tc.indexed && got.FirstRelatedChild(219, flags) != 3 {
				t.Fatal("first matching child wins")
			}
			if !tc.indexed && got.FirstRelatedChild(219, flags) != 0 {
				t.Fatal("discarded partial index was consulted")
			}
		})
	}
}
