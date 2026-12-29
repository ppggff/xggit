package workspace

import (
	"maps"
	"slices"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestInstallationReplacesOnceAndKeepsMergedReading(t *testing.T) {
	repos := map[int]*gitread.Repo{
		1: {Path: "/old"}, 2: {Path: "/work", Common: "/one/.git"},
		3: {Path: "/other"}, 4: {Path: "/old"}, 5: {Path: "/one", Common: "/one/.git"},
	}
	desc := func(i int) (*gitread.Repo, bool) { return repos[i], i == 1 || i == 4 }
	tabs := workspacenav.Of(1, 2, 3, 4)
	tabs.Select(3)
	order, active, merged := Installation(tabs.All(), tabs.Current(), 5, "/old", true, false, desc)
	if !slices.Equal(order, []int{5, 3, 4}) || active != 3 || !slices.Equal(merged, []int{2}) || tabs.Len() != 4 {
		t.Fatal(order, active, merged)
	}
	order, active, _ = Installation(tabs.All(), tabs.Current(), 5, "/absent", false, true, desc)
	if !slices.Equal(order, []int{1, 2, 3, 4, 5}) || active != 5 {
		t.Fatal(order, active)
	}
	old := Worktrees[int]{Path: "old", Pages: []int{2, 3, 4}, Main: map[string]int{"new": 9, "other": 8}}

	next := Worktrees[int]{Path: "new", Pages: []int{1}}
	mains, extra := next.Merged(old)
	if !maps.Equal(mains, map[string]int{"new": 1, "old": 2, "other": 8}) || !slices.Equal(extra, []int{3, 4}) {
		t.Fatal(mains, extra)
	}
	next.Main = mains
	more, _ := next.Merged(Worktrees[int]{Main: map[string]int{"x": 10}})
	if mains["x"] != 0 || more["x"] != 10 {
		t.Fatal("shared map")
	}
	if main, selected, ok := MergedReading(old.Pages, 4); !ok || main != 2 || selected != 4 {
		t.Fatal(main, selected, ok)
	}
	if _, _, ok := MergedReading(nil, 0); ok {
		t.Fatal("empty reading")
	}
}
