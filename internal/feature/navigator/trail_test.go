package navigator

import (
	"fmt"
	"slices"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

type stopFixture struct {
	stop    Stop[int]
	payload *string
}

func (v stopFixture) Stop() Stop[int] { return v.stop }
func entry(page int, id string) stopFixture {
	return stopFixture{Stop[int]{Page: page, Commit: id}, &id}
}

func TestTrailRetainsOnlyTheReachableBranch(t *testing.T) {
	var n Trail[int, stopFixture]
	if n.Can(0) || n.Push(entry(0, "invalid")).Len() != 0 {
		t.Fatal("invented a visit")
	}
	for i := 1; i <= 100; i++ {
		n = n.Push(entry(i, fmt.Sprint(i)))
	}
	if n.Index() != 99 || n.Can(1) || !n.Can(-99) || n.Can(-100) {
		t.Fatal("wrong limits")
	}
	before := n
	first := n.At(0)
	n = n.Push(entry(101, "next"))
	if n.Index() != 99 || n.Len() != 100 || before.At(0).payload != first.payload || n.At(0).stop.Page != 2 {
		t.Fatal("eviction changed a previous value")
	}
	check := func(v Trail[int, stopFixture], removed map[*string]bool) {
		t.Helper()
		for _, row := range v.visits[:cap(v.visits)] {
			if row != nil && removed[row.payload] {
				t.Fatal("removed history window retained by the backing array")
			}
		}
	}
	check(n, map[*string]bool{first.payload: true})
	branch := n.AtIndex(2)
	removed := map[*string]bool{}
	for i, row := range branch.All() {
		if i >= 3 {
			removed[row.payload] = true
		}
	}
	branch = branch.Push(entry(4, "branch"))
	if branch.Len() != 4 || branch.Index() != 3 || branch.Can(1) || !n.Can(-99) || n.At(99).stop.Page != 101 {
		t.Fatal("forward branch was shared")
	}
	check(branch, removed)
	previous := branch
	removed[branch.At(2).payload], removed[branch.At(3).payload] = true, true
	branch = branch.WithoutPage(4)
	if branch.Len() != 2 || branch.Index() != 1 || previous.Len() != 4 || branch.WithoutPage(9).Len() != 2 {
		t.Fatal("closed page still reachable")
	}
	check(branch, removed)
	if v := branch.AtIndex(0).WithoutPage(2); v.Index() != 0 || v.At(0).stop.Page != 3 || v.WithoutPage(3).Can(0) {
		t.Fatal("no surviving predecessor")
	}
}

func TestTrailFillingAndReconciliationPreserveEarlierSnapshots(t *testing.T) {
	var n Trail[int, stopFixture]
	old := entry(1, "")
	next := entry(1, "new")
	next.stop.Target.SinglePath = "a.go"
	n = n.Push(old).Push(entry(2, "tail")).AtIndex(0)
	filled := n.Push(next)
	if filled.Len() != 2 || !filled.Can(1) || filled.At(0).payload != next.payload || n.At(0).payload != old.payload {
		t.Fatal("filling the current stop truncated or rewrote the saved trail")
	}
	again := entry(1, "new")
	again.stop.Target = next.stop.Target
	replaced := filled.Push(again)
	if replaced.Len() != 2 || replaced.At(0).payload != again.payload || filled.At(0).payload != next.payload {
		t.Fatal("duplicate target added an entry")
	}
	changed := replaced.Update(func(x stopFixture) (stopFixture, bool) { return entry(1, "cold"), x.stop.Page == 1 })
	if changed.At(0).stop.Commit != "cold" || changed.At(1).payload != replaced.At(1).payload || replaced.At(0).stop.Commit != "new" {
		t.Fatal("aliased window replacement")
	}
	prior := old.stop
	prior.Target.SinglePath = "other"
	if prior.FilledBy(next.stop) || next.stop.FilledBy(next.stop) || old.stop.FilledBy(entry(2, "new").stop) {
		t.Fatal("wrong page, target, or loaded stop accepted")
	}
	if !old.stop.FilledBy(next.stop) {
		t.Fatal("a first window cannot arrive")
	}
}

func TestTrailIdentityKeepsScopeOrderAndWindowStart(t *testing.T) {
	base := Stop[int]{Page: 1, Commit: "a", Start: 7, Query: gitread.Query{Tips: []string{"a", "b"}, Exact: []string{"a"}, Skip: 7, Limit: 10, Filters: []gitread.HistoryFilter{{Path: "p"}}}}
	other := base
	other.Query.Skip, other.Query.Limit = 0, 0
	if !base.Same(other) {
		t.Fatal("page length changed target")
	}
	for name, mutate := range map[string]func(*Stop[int]){
		"page": func(v *Stop[int]) { v.Page++ }, "commit": func(v *Stop[int]) { v.Commit = "b" }, "start": func(v *Stop[int]) { v.Start++ },
		"tip order": func(v *Stop[int]) { v.Query.Tips = []string{"b", "a"} }, "exact": func(v *Stop[int]) { v.Query.Exact = nil },
		"filter": func(v *Stop[int]) { v.Query.Filters = nil }, "side": func(v *Stop[int]) { v.Target.Side = 1 },
		"compare": func(v *Stop[int]) { v.Target.Comparison.Old = "prior" },
	} {
		v := base
		mutate(&v)
		if base.Same(v) || base.Reconciles(v, false) {
			t.Fatal("conflated", name)
		}
		window := name == "start" || name == "tip order" || name == "exact" || name == "filter"
		if base.Reconciles(v, true) != window {
			t.Fatal("window compatibility", name)
		}
	}
	a, b := entry(1, "x").stop, entry(1, "x").stop
	a.Query.Exact = []string{}
	if a.Same(b) {
		t.Fatal("lost explicit empty selection")
	}
	a.Query.Exact = nil
	a.Target = readtarget.ReadingTarget{SinglePath: "file"}
	if a.SameTarget(b) {
		t.Fatal("lost path")
	}
}

func TestRestoreTrailDropsOldAndMissingOwnersBeforeSelection(t *testing.T) {
	saved := make([]int, 105)
	for i := range saved {
		saved[i] = i + 1
	}
	var seen []int
	bind := func(k int) (stopFixture, bool) { seen = append(seen, k); return entry(k, "cold"), k != 8 }
	n := RestoreTrail[int](saved, 7, bind)
	if n.Len() != 99 || n.Index() != 1 || n.At(1).stop.Page != 7 || n.At(2).stop.Page != 9 || !slices.Equal(seen, saved[5:]) {
		t.Fatal(n.Len(), n.Index(), seen)
	}
	if v := RestoreTrail[int](saved, 0, bind); v.Index() != 0 || v.At(0).stop.Page != 6 {
		t.Fatal("evicted selection")
	}
	if v := RestoreTrail[int](saved, 999, bind); v.Index() != 98 {
		t.Fatal("selection after final page")
	}
	if v := RestoreTrail[int]([]int{8}, 0, bind); v.Len() != 0 || v.Can(0) {
		t.Fatal("missing owner retained")
	}
}

func TestTrailKeepsHeadScopedVisitsAndForwardRemovalStable(t *testing.T) {
	a, b := entry(1, "one"), entry(1, "two")
	a.stop.Target.Scope = "staged"
	b.stop.Target.Scope = "staged"
	if !a.stop.SameTarget(b.stop) || !a.stop.Reconciles(b.stop, false) {
		t.Fatal("staged head stopped following the worktree")
	}
	a.stop.Commit = ""
	if !a.stop.FilledBy(b.stop) || !a.stop.Reconciles(b.stop, false) {
		t.Fatal("first loaded visit rejected")
	}
	n := Trail[int, stopFixture]{}.Push(entry(2, "a")).Push(entry(3, "b")).Push(entry(4, "c")).AtIndex(0)
	if n.AtIndex(10).Index() != 0 || n.AtIndex(-1).Index() != 0 || n.WithoutPage(3).Index() != 0 {
		t.Fatal("removing a forward page moved current index")
	}
	count := 0
	for range n.All() {
		count++
		if count == 2 {
			break
		}
	}
	if count != 2 {
		t.Fatal(count)
	}
}

func TestRelativeVisitNeverMovesCursorBeforePublication(t *testing.T) {
	var n Trail[int, stopFixture]
	if _, ok := n.IndexAt(0); ok {
		t.Fatal("empty trail")
	}
	n = n.Push(entry(1, "a")).Push(entry(2, "b")).Push(entry(3, "c")).AtIndex(1)
	for delta := -2; delta <= 2; delta++ {
		index, ok := n.IndexAt(delta)
		if ok != (delta >= -1 && delta <= 1) || ok != n.Can(delta) || ok && n.At(index).stop.Page != 2+delta || n.Index() != 1 {
			t.Fatal(delta, index, ok, n.Index())
		}
	}
}
