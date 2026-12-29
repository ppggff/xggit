package catalog

import (
	"slices"
	"testing"

	"xggit/internal/feature"
)

func TestWorktreeSwitchUsesLastMatchingPageAndParksOldMainOnce(t *testing.T) {
	type page struct{ path, title string }
	where := func(p *page) string { return p.path }
	fresh := func() page { return page{"target", "fresh"} }
	var first Worktrees[page]
	if first.Switch("target", fresh, where) || first.Location != "target" || first.Pages[0] != fresh() || first.Switch("target", nil, nil) {
		t.Fatal(first)
	}
	old := page{"old", "current"}
	secondary := page{"docs", "other"}
	v := Worktrees[page]{Location: "old", Active: 1, Pages: []page{old, secondary}, Parked: []page{{"old", "stale"}, {"target", "1"}, {"old", "stale-2"}, {"target", "2"}, secondary}}
	if !v.Switch("target", fresh, where) || v.Active != 0 || v.Pages[0].title != "2" || v.Pages[1] != secondary || !slices.Equal(v.Parked, []page{old, secondary}) {
		t.Fatal(v)
	}
	v.Parked = nil
	if !v.Switch("next", func() page { return page{"next", "new"} }, where) || len(v.Parked) != 1 || v.Parked[0].title != "2" {
		t.Fatal(v)
	}
}
func TestReplacementOrderAndReceiptKeepUnrelatedForeground(t *testing.T) {
	owners := SourceOwners[int, int, int]{{session: 2}, {session: 3}}
	order, err := owners.Replace(slices.All([]int{1, 2, 4, 3}), 5, 4)
	if err != nil || order.At != 1 || order.Selected != 2 || !slices.Equal(order.Kept, []int{1, 5, 4}) || !slices.Equal(order.Retired, []int{2, 3}) {
		t.Fatal(order, err)
	}
	order, err = owners.Replace(slices.All([]int{1, 2, 3, 4}), 3, 2)
	if err != nil || order.Selected != 1 || !slices.Equal(order.Kept, []int{1, 3, 4}) || !slices.Equal(order.Retired, []int{2}) {
		t.Fatal(order, err)
	}
	if _, err := owners.Replace(slices.All([]int{1}), 3, 1); err == nil {
		t.Fatal("missing original")
	}
	if tr := owners.Transition(3, 5, false, nil, ""); tr.Prior != 3 || !tr.Navigates() || tr.Kind != "repository.reconfigured" {
		t.Fatal(tr)
	}
	location := func(int) string { return "same" }
	if tr := owners.Transition(1, 3, true, location, "same"); tr.Prior != 3 || tr.Navigates() {
		t.Fatal(tr)
	}
	tr := owners.Transition(1, 3, true, location, "other")
	effect := tr.Effect(feature.LifecycleSummary{PageID: "before"}, feature.LifecycleSummary{PageID: "after"}, "ref", 2, 3, 4)
	z := feature.LifecycleFact.In(effect.After)
	if effect.Kind != "repository.worktree.applied" || z.SourceID != "ref" || z.PageID != "after" || z.References != 2 || z.Worktrees != 3 || z.Stashes != 4 {
		t.Fatal(effect, z)
	}
	closed := Retired(*z)
	if got := feature.LifecycleFact.In(closed.After); got.PageID != "after" || got.Phase != "closed" || z.Phase == "closed" {
		t.Fatal(got)
	}
	result := (SourceResult{}).WithInstallation(true, 2)
	if !result.Installed || !result.ReusedSession || result.Retired != 2 || result.ReadingReady {
		t.Fatal(result)
	}
}
func TestReplacementReadingsRemoveSelectedFromInactiveSources(t *testing.T) {
	h := newHost(t)
	h.read(t, "alpha", "a-other")
	h.show(SavedWindow{Window: Window{Open: true, Selected: "alpha"}})
	v, err := PrepareSelected(h, "alpha", "a-other", h.token())
	if err != nil {
		t.Fatal(err)
	}
	active := readingSample{source: "a-other", path: "/alpha-2", body: "current"}
	sessions := []readingSample{{source: "b-main"}, {path: "/alpha", body: "park"}, active}
	open, parked := ReplaceReadings(v, v.Reference(), true, 3, active, sessions, map[string]readingSample{"alpha/a-other": {body: "stale"}})
	if len(open) != 2 || open[0].source != "b-main" || open[1] != active || len(parked) != 1 || parked["alpha/a-main"].body != "park" {
		t.Fatal(open, parked)
	}
	h.bind(t, v, found("/alpha-2"))
	if _, _, save := v.StagePanel(h, false, nil); save {
		t.Fatal("no active source")
	}
	var editor SavedWindow
	if _, _, save := v.StagePanel(h, true, &editor); !save || editor.Window.Selected != "a-other" {
		t.Fatal(editor)
	}
}
