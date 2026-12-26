package history

import (
	"reflect"
	"slices"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

func TestHistoryInverseRecognizesOnlyPublishedHistory(t *testing.T) {
	f := Feature()
	if len(f.Inverses) != 2 || len(f.Policies) != 3 {
		t.Fatal("inverses missing")
	}
	var ready, other cmdkernel.Target
	feature.BodyFact.Set(&ready, &feature.BodySummary{Kind: "history"})
	feature.BodyFact.Set(&other, &feature.BodySummary{Kind: "detail"})
	for i, r := range f.Inverses {
		if r.Kind() != []string{"filter", "scope"}[i] || r.Origin() != "page.body.ready" || !r.Matches(cmdkernel.Effect{Kind: r.Origin(), After: ready}) {
			t.Fatal("missing link", r)
		}
		for _, e := range []cmdkernel.Effect{{Kind: r.Origin(), Before: ready}, {Kind: r.Origin(), After: other}, {Kind: "failed", After: ready}} {
			if r.Matches(e) {
				t.Fatal("linked unrelated change")
			}
		}
	}
	for _, p := range f.Policies {
		kinds := []string{"filter", "scope"}
		if p.ID == undoFilter {
			kinds = kinds[:1]
		}
		if !slices.Equal(p.Kinds, kinds) || p.Condition == "" {
			t.Fatal(p)
		}
	}
}
func TestHistoryInverseChecksAppliedAndLegacyEndpoints(t *testing.T) {
	filter, scope := Inverse{}, Inverse{scope: true}
	if filter.ScopeOnly() || !scope.ScopeOnly() {
		t.Fatal("scope and filter confused")
	}
	for _, kind := range []string{"history", "file", "revision", "tag"} {
		a := Filter{Context: []string{kind, "work", "rev"}, ReferenceMode: "selected", Included: map[string]bool{"one": true}}
		b := a.Clone()
		b.Context[2] = "other"
		if SameFilter(a, b) != (kind != "tag") || a.Context[2] != "rev" || b.Context[2] != "other" {
			t.Fatal(kind, "legacy revision changed intent")
		}
		b = a.Clone()
		b.Context[1] = "other"
		if SameFilter(a, b) {
			t.Fatal("worktree ignored")
		}
		b = a.Clone()
		b.Context = append(b.Context, "tip")
		if filter.Blocked(a, b, false) == "" || filter.Blocked(a, b, true) != "" {
			t.Fatal("frozen and dynamic tips confused")
		}
		b.Query.Text = "applied elsewhere"
		if filter.Blocked(a, b, true) == "" || scope.Blocked(a, b, true) != "" || scope.Blocked(a, b, false) == "" {
			t.Fatal("wrong scope owner")
		}
		b.Included["x"] = true
		if scope.Blocked(a, b, true) == "" || a.Included["x"] {
			t.Fatal("stale reference scope")
		}
	}
	if filter.Blocked(Filter{}, Filter{}, true) != "" {
		t.Fatal("a short legacy context needs no truncation")
	}
	if SameFilter(Filter{}, Filter{Context: []string{"fixed"}}) {
		t.Fatal("short context ignored")
	}
}
func TestHistoryInverseRestoresOnlyItsOwnedFields(t *testing.T) {
	live := gitread.Query{Text: "old", Kind: "提交", Tips: []string{"live"}, Exact: []string{"current"}, Skip: 6, Limit: 80}
	now := State{}.WithQuery(live).WithDraft(historyread.NewDraft().Show(live))
	target := Filter{ReferenceMode: "selected", Included: map[string]bool{"a": true, "off": false}, Hidden: map[string]bool{"b": true, "off": false}, Query: gitread.Query{Text: "new", Kind: "提交", Follow: true, Skip: 90, Limit: 92, Tips: []string{"old"}, Exact: []string{"new"}}}
	for _, only := range []bool{false, true} {
		r := Inverse{scope: only}
		current := Filter{Query: live, Context: []string{"base"}}
		selected := r.Requested(current, target)
		q := r.Query(now, target, []string{"resolved"}, 40)
		next := r.Install(now, target)
		want := target.Query
		if only {
			want = live
		}
		want.Skip, want.Limit, want.Tips = live.Skip, live.Limit, live.Tips
		if !SameQuery(next.Query(), want) || next.Follow() != want.Follow || next.Draft().Text() != want.Text || next.ReferenceMode() != "selected" || !reflect.DeepEqual(next.Included(), map[string]bool{"a": true}) || !reflect.DeepEqual(next.Hidden(), map[string]bool{"b": true}) {
			t.Fatal(only, "install", next.Query(), next.Draft())
		}
		if next := r.Install(now.WithDraft(now.Draft().WithText("typed")), target); next.Draft().Text() != "typed" {
			t.Fatal("unsubmitted input erased")
		}
		want.Skip, want.Limit, want.Tips = 0, 40, []string{"resolved"}
		if !SameQuery(q, want) {
			t.Fatal("prepared query", q)
		}
		if only {
			if !SameQuery(selected.Query, live) || selected.ReferenceMode != "selected" || !reflect.DeepEqual(selected.Included, next.Included()) || !reflect.DeepEqual(selected.Hidden, next.Hidden()) || !slices.Equal(selected.Context, current.Context) {
				t.Fatal("scope request", selected)
			}
		} else if !reflect.DeepEqual(selected, target) {
			t.Fatal("filter request", selected)
		}
		q.Exact[0] = "bad"
		selected.Included["bad"] = true
		selected.Hidden["bad"] = true
		if target.Included["bad"] || target.Hidden["bad"] || target.Query.Exact[0] != "new" || !SameQuery(now.Query(), live) || now.Draft().Text() != "old" {
			t.Fatal("mutated input")
		}
	}
}
