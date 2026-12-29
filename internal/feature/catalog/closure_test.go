package catalog

import (
	"fmt"
	"slices"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/repocatalog"
)

func TestClosureRequiresAllSessionsOfTheSameSource(t *testing.T) {
	h := newHost(t)
	c := h.engine.Snapshot()
	change, err := PrepareArchiving(h, CloseCommand, "alpha", h.token())
	if err != nil {
		t.Fatal(err)
	}
	paths := map[int]string{1: "/alpha", 2: "/alpha", 3: "/alpha-2", 4: "/gone"}
	s := LiveSessions[int]{All: slices.All([]int{1, 2, 3, 4}), Reference: func(i int) (repocatalog.Reference, bool) { return c.Resolve(paths[i]) }}
	location := func(i int) string { return paths[i] }
	targets := s.ClosureTargets(change)
	if !slices.Equal(targets, []int{1, 2}) || s.ValidateClosure(h, change, targets) != nil || s.ValidateClosure(h, change, []int{2, 1}) == nil {
		t.Fatal(targets)
	}
	for _, bad := range [][]int{{1}, {4}, {5}} {
		if _, _, err := s.Closing(bad, location); err == nil {
			t.Fatal("incomplete selection", bad)
		}
	}
	closed, set, err := s.Closing([]int{2, 1}, location)
	if err != nil || !slices.Equal(closed, targets) {
		t.Fatal(closed, err)
	}
	open := []readingSample{{source: "a-other", path: "/alpha"}, {source: "", path: "/alpha", body: "legacy"}, {source: "b-main", path: "/beta"}}
	kept, stored := CloseReadings(set, h.engine.Store(), open, nil)
	if !slices.Equal(kept, []readingSample{open[0], open[2]}) || stored["alpha/a-main"].body != "legacy" || stored["alpha/a-main"].source != "a-main" || open[1].source != "" {
		t.Fatal(kept, stored)
	}
	got := change.Result()
	if got.SourceID != "a-main" || got.EntryID != "alpha" || got.Archived || !ClosureCommand(CloseCommand) || !ClosureCommand(RemoveCommand) || !ClosureCommand(RestoreCommand) || ClosureCommand("catalog.open") {
		t.Fatal(got)
	}
	in := feature.LifecycleSummary{PageID: "p", PageKind: "history"}
	ref, _ := s.Reference(1)
	before, after := feature.CatalogSummary{SourceID: "before"}, feature.CatalogSummary{SourceID: "after"}
	effect := change.Closed(ref, in, feature.CatalogFact.Of(&before), feature.CatalogFact.Of(&after))
	a, z := feature.LifecycleFact.In(effect.Before), feature.LifecycleFact.In(effect.After)
	if effect.Kind != "repository.closed" || a.PageID != "p" || z.PageID != "" || z.PageKind != "" || z.Operation != CloseCommand || z.SourceID != "a-main" || z.Phase != "closed" || feature.CatalogFact.In(effect.After).SourceID != "after" {
		t.Fatal(a, z)
	}
	next := change.Activated(in, feature.LifecycleSummary{PageID: "q"})
	if next.Kind != "repository.activated" || feature.LifecycleFact.In(next.After).PageID != "q" {
		t.Fatal(next)
	}
}

func TestClosingEffectsFollowDurableProgressAndResolveEverySource(t *testing.T) {
	h := newHost(t)
	change, err := PrepareArchiving(h, CloseCommand, "alpha", h.token())
	if err != nil {
		t.Fatal(err)
	}
	s := LiveSessions[int]{Reference: func(i int) (repocatalog.Reference, bool) {
		return repocatalog.Reference{EntryID: "alpha", SourceID: "a-main"}, i != 4
	}}
	describe := func(i int, phase string) feature.LifecycleSummary {
		return feature.LifecycleSummary{PageID: fmt.Sprint(i), Phase: phase}
	}
	facts := func(i int) (cmdkernel.FactValue, cmdkernel.FactValue) {
		return cmdkernel.FactValue{}, cmdkernel.FactValue{}
	}
	if effects, err := s.ClosingEffects(change, []int{1, 4}, 1, 3, describe, facts); err == nil || effects != nil {
		t.Fatal("published partial identity", effects)
	}
	for _, pair := range [][2]int{{1, 3}, {0, 3}, {3, 3}, {2, 0}} {
		effects, err := s.ClosingEffects(change, []int{1, 2}, pair[0], pair[1], describe, facts)
		activate := pair[0] != pair[1] && pair[1] != 0
		if err != nil || len(effects) < 2 || (len(effects) == 3) != activate || effects[0].Kind != "repository.closed" || feature.LifecycleFact.In(effects[1].Before).PageID != "2" {
			t.Fatal(pair, effects, err)
		}
		if activate && (effects[2].Kind != "repository.activated" || feature.LifecycleFact.In(effects[2].After).PageID != "3") {
			t.Fatal(pair)
		}
	}
	initial := change.Result()
	saved := initial.AfterSave(true)
	done := saved.AfterClosing(2)
	if initial.CatalogSaved || !saved.CatalogSaved || !saved.Archived || saved.Closed != 0 || done.Closed != 2 || !done.CatalogSaved {
		t.Fatal(initial, saved, done)
	}
}
