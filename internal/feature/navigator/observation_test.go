package navigator

import (
	"testing"
)

func TestDescribeTrailUsesLiveThenSavedPageKeys(t *testing.T) {
	var n Trail[int, stopFixture]
	if v := n.Describe(nil, nil); v != (Navigation{}) {
		t.Fatal(v)
	}
	back, here, next := entry(1, "a"), entry(2, "b"), entry(0, "c")
	back.stop.Target.Comparison.Old = "old"
	back.stop.Target.Comparison.New = "new"
	next.stop.Start = 7
	n = Trail[int, stopFixture]{visits: []*stopFixture{&back, &here, &next}, index: 1}
	v := n.Describe(func(p int) string {
		if p != 1 {
			t.Fatal(p)
		}
		return "live"
	}, func(h stopFixture) string {
		if h.stop.Page != 0 {
			t.Fatal(h.stop.Page)
		}
		return "saved"
	})
	if v != (Navigation{Index: 1, Count: 3, Back: ID("live", "a", "old", "new", "0"), Forward: ID("saved", "c", "", "", "7")}) {
		t.Fatal(v)
	}
}
