package search

import (
	"testing"

	"xggit/internal/feature"
	"xggit/internal/filecontent"
	"xggit/internal/pagekind"
)

func TestSearchReadDistinguishesDraftRefreshAndSubset(t *testing.T) {
	v := SavedQuery{SearchApplied: true, AppliedSearch: "old"}
	pos := Saved{MatchSelected: []int{2}}
	target := v.RestoredTarget(true, query, "other", &pos)
	pos.MatchSelected[0] = 3
	if target.Query.Text != "old" || target.Place.MatchSelected[0] != 2 || v.RestoredTarget(false, query, "other", nil).Query != query || v.RestoredTarget(false, Query{}, "legacy", nil).Query.Text != "legacy" {
		t.Fatal(target)
	}
	if _, ok := New().StartQuery(query, false, nil); ok {
		t.Fatal("no search to repeat")
	}
	if _, _, ok := New().SelectedResults(); ok {
		t.Fatal("empty subset")
	}
	s := shown().WithSelection(2, []int{1, 2})
	subset, results, ok := s.SelectedResults()
	if !ok || len(subset) != 2 || results.Len() != 2 || subset[0] != targetOf(hits[1]) {
		t.Fatal(subset)
	}
	for _, record := range []bool{false, true} {
		repeat, ok := s.StartQuery(query, record, func() State { return s })
		if !ok || repeat.Place == nil || repeat.Place.MatchRow != 2 {
			t.Fatal(repeat)
		}
	}
	next := Query{Text: "new", Regexp: true}
	fresh, ok := s.StartQuery(next, true, func() State { return s })
	if !ok || fresh.Place != nil || fresh.Query != next {
		t.Fatal(fresh)
	}
	waiting, ok := s.Awaiting(target).StartQuery(next, false, func() State { return s })
	if !ok || !waiting.Saved || waiting.Query != target.Query {
		t.Fatal(waiting)
	}
	plan := s.Within(subset).Freeze("revision", fresh)
	if plan.RecordQuery().Text != "new" || !plan.RecordQuery().Regexp || plan.RecordQuery().Kind != "版本代码" {
		t.Fatal(plan)
	}
	if _, ok := plan.TrackedQuery(); ok {
		t.Fatal("restored search tracked as a new submission")
	}
	if d := plan.Delivery(results, "ready", false); d.Remember != nil || !d.Context {
		t.Fatal("passive search remembered", d)
	}
	plan = plan.WithRecording("/repo", true)
	if q, ok := plan.TrackedQuery(); !ok || q.Text != "new" || !q.Regexp || q.Kind != "版本代码" {
		t.Fatal(q, ok)
	}
	if d := plan.Delivery(results, "ready", false); d.Remember != nil || !d.Context || d.Body.Count != 2 {
		t.Fatal(d)
	}
	plan.Subset = nil
	if d := plan.Delivery(results, "failed", true); d.Context || d.Remember != nil || d.Body.Count != 0 {
		t.Fatal(d)
	}
	d := plan.Delivery(results, "ready", false)
	if d.Remember == nil || !d.Remember.Code() || d.Remember.Revision != "revision" || d.Remember.Worktree != "/repo" || d.Remember.Query.Text != "new" {
		t.Fatal(d)
	}
	d.Remember.Query.Text = "other"
	if q, ok := plan.TrackedQuery(); !ok || q.Text != "new" {
		t.Fatal("delivery mutated tracking", q)
	}
	refresh := plan.WithRecording("/repo", false)
	if d := refresh.Delivery(results, "ready", false); d.Remember != nil {
		t.Fatal(d)
	}
	if _, e := ResultStep(true, true, "", "a", "b"); e == nil {
		t.Fatal("modal")
	}
	if _, e := ResultStep(false, true, "", "a", "b"); e == nil {
		t.Fatal("closing")
	}
	if step, e := ResultStep(false, false, "previous", "a", "b"); e != nil || !step.Previous || step.ProjectionToken != "a" || step.SelectionToken != "b" {
		t.Fatal(step, e)
	}
}

func TestMatchedFileAndNearbyReadingRequireOriginalContent(t *testing.T) {
	o := FileFor("rev", hits[0])
	if o.Title() != "文件 · a.go" || o.Check(&filecontent.Content{Raw: []byte("hit one")}) != nil || o.Check(&filecontent.Content{Raw: []byte("gone")}) == nil || o.Check(&filecontent.Content{Large: true}) == nil {
		t.Fatal(o)
	}
	s := shown()
	if !s.NeedsContext() || New().NeedsContext() {
		t.Fatal("readiness")
	}
	if _, _, err := PrepareNearby(false, nil); err == nil {
		t.Fatal("missing page")
	}
	if _, _, err := PrepareNearby(true, func() (State, pagekind.Kind, string) { return s, pagekind.File, "rev" }); err == nil {
		t.Fatal("wrong kind")
	}
	wanted, ok, err := PrepareNearby(true, func() (State, pagekind.Kind, string) { return s, pagekind.Search, "rev" })
	if err != nil || !ok || s.Asking(wanted).NeedsContext() {
		t.Fatal(ok, err)
	}
	_, to := wanted.Targets("rev", s, feature.LifecycleSummary{})
	if body := feature.BodyFact.In(to); body.Path != "a.go" || body.Status != "pending" {
		t.Fatal(body)
	}
	s = s.Asking(wanted).WithNearby(wanted, fileA).WithSelection(1, []int{1})
	wanted, ok = s.Unread("rev")
	if !ok || !wanted.Known() {
		t.Fatal(wanted)
	}
	_, to = wanted.Targets("rev", s, feature.LifecycleSummary{})
	if body := feature.BodyFact.In(to); body.Count != len(fileA) || body.Status != "ready" {
		t.Fatal(body)
	}
	if v := s.NavigationState(s.Summary("rev"), "projection", "selection", "loaded"); v.ContextState != "loaded" || v.ProjectionToken != "projection" || v.SelectionToken != "selection" {
		t.Fatal(v)
	}
	if HistoryNavigation("", 0, 1, 0, false) != nil || !HistoryNavigation("", 1, 1, 0, true).CanNext || HistoryNavigation("query", 0, 0, 0, true).CanNext {
		t.Fatal("history boundaries")
	}
}
