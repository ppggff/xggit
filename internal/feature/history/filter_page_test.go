package history

import (
	"context"
	"slices"
	"testing"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestFilterPageFreezesOnlyOwnedQueryAndAppliedReferences(t *testing.T) {
	q := gitread.Query{Text: "shown", Tips: []string{"tip"}, Limit: 1000, Skip: 10}
	s := State{}.WithQuery(q).WithFollow(true).WithReferenceMode("selected").WithIncluded(map[string]bool{"new": true, "off": false})
	p := FilterPage{Kind: pagekind.History, Worktree: "/repo", Source: "blob"}
	f := s.CurrentFilter(p)
	if !slices.Equal(f.Context, []string{"history", "/repo", ""}) || f.Query.Tips != nil || f.Query.Limit != 0 || f.Query.Skip != 0 || !f.Query.Follow || len(f.Included) != 1 || f.Hidden == nil {
		t.Fatal(f)
	}
	if !SameFilter(f, s.Baseline(p)) || !SameFilter(f, s.DisplayedFilter(p)) {
		t.Fatal("first traversal")
	}
	s = s.WithAppliedFilter(&Filter{Included: map[string]bool{"old": true, "off": false}, Query: gitread.Query{Text: "earlier"}})
	base, v := s.Baseline(p), s.DisplayedFilter(p)
	if v.Query.Text != "shown" || base.Query.Text != "earlier" || base.ReferenceMode != "selected" || v.ReferenceMode != "selected" || !v.Included["old"] || len(v.Included) != 1 || v.Included["new"] {
		t.Fatal(base, v)
	}
	delete(v.Included, "old")
	if !s.AppliedFilter().Included["old"] {
		t.Fatal("displayed references shared")
	}
	p.Kind = pagekind.Revision
	frozen := s.WithReferenceMode("fixed").CurrentFilter(p)
	if !slices.Equal(frozen.Context, []string{"revision", "/repo", "", "tip"}) {
		t.Fatal(frozen)
	}
	pre := s.SavedRange(pagekind.File, gitread.Query{}, SavedInputs{Path: "old"}, nil, "selected", f.Included, nil, true)
	if pre.Mode() != "fixed" || pre.Query().Path != "old" || !pre.Included()["new"] {
		t.Fatal(pre)
	}
	legacy := SubmittedFilter(&Filter{Context: []string{}, Hidden: map[string]bool{"off": false}})
	if legacy.Context != nil || legacy.Included == nil || legacy.Hidden == nil || len(legacy.Hidden) != 0 || SubmittedFilter(nil) != nil {
		t.Fatal(legacy)
	}
	if ReferenceVersion("refs", "head", "branch", nil) != cmdkernel.Key([]any{"refs", "head", "branch", []gitread.Ref(nil)}) {
		t.Fatal("reference identity")
	}
}

func TestInverseReplaysTheAppliedEndWithFreshTips(t *testing.T) {
	s := State{}.WithReferenceMode("all").WithQuery(gitread.Query{Text: "applied", Tips: []string{"fixed"}})
	p := FilterPage{Kind: pagekind.History}
	after := s.DisplayedFilter(p)
	before := after.Clone()
	before.Query.Text = "previous"
	r := Inverse{}
	if r.CheckReplay(s, p, before, after, false) != "" || r.CheckReplay(s, p, before, after, true) == "" {
		t.Fatal("wrong replay direction")
	}
	var target cmdkernel.Target
	if r.BindFilter(&target, after) != cmdkernel.Key(after) || ScopeFact.In(target) != nil {
		t.Fatal("filter key")
	}
	repo := &gitread.Repo{Head: "head"}
	got, q := r.Replay(s, p.Kind, before, after, false, 200, repo, nil, nil)
	if !SameFilter(got, before) || q.Text != "previous" || q.Skip != 0 || q.Limit != 200 || !slices.Equal(q.Tips, []string{"head"}) {
		t.Fatal(got, q)
	}
	got, q = r.Replay(s, pagekind.File, before, after, true, 500, nil, nil, nil)
	if !SameFilter(got, after) || !slices.Equal(q.Tips, []string{"fixed"}) {
		t.Fatal(got, q)
	}
	r = Inverse{scope: true}
	if r.CheckReplay(s, p, before, after, true) != "" || r.BindFilter(&target, before) != s.Scope().Key || ScopeFact.In(target) == nil {
		t.Fatal("scope fact")
	}
}

func TestQueryEditBaseAndPublishedFailureStayIndependent(t *testing.T) {
	s := State{}.WithQuery(gitread.Query{Text: "displayed"})
	pending := Queries{}.Start(QueryFailure{Kind: "history", Query: gitread.Query{Text: "pending"}, Scope: &Filter{ReferenceMode: "pending"}})
	base := func() Filter { return Filter{ReferenceMode: "applied"} }
	if pending.EditScope(base).ReferenceMode != "pending" || pending.EditBase(s).Text != "pending" {
		t.Fatal("pending edit became applied")
	}
	q := pending.Settled(pending.Attempt(), context.Canceled)
	if q.EditScope(base).ReferenceMode != "applied" || q.EditBase(s).Text != "displayed" {
		t.Fatal("cancel applied changes")
	}
	if busy := q.FilterView(Filtering{Busy: true}, nil); busy.Failure != nil || busy.CheckEdit() == nil {
		t.Fatal(busy)
	}
	v := q.FilterView(Filtering{}, func() RetryContext { return RetryContext{History: true} })
	if v.Status != "canceled" || v.Action != "retry" || v.CheckEdit() != nil || v.Failure == nil {
		t.Fatal(v)
	}
	v.Failure.Scope.ReferenceMode = "changed"
	if q.Failed().Scope.ReferenceMode != "pending" {
		t.Fatal("view mutated original retry")
	}
}

func TestRemoveMixedScopeRebuildsFromPublishedInputs(t *testing.T) {
	s := State{}.WithReferenceMode("selected").WithIncluded(map[string]bool{"refs/heads/a": true}).WithQuery(gitread.Query{Text: "old", Path: "file"})
	const id = "history.condition.remove"
	tr := func(k string) string { return k }
	c := s.PageConditions(pagekind.History, false, false, false, Filtering{}.Status())
	if !c.History || !c.Table || !c.Editable || !c.Dynamic || !c.Searched {
		t.Fatal(c)
	}
	for _, key := range []string{"text", "include:refs/heads/a", "all"} {
		if err := s.ValidateConfiguration(id, key, pagekind.History, false, tr); err != nil {
			t.Fatal(key, err)
		}
	}
	if s.ValidateConfiguration(id, "other", pagekind.History, false, tr) == nil || s.ValidateConfiguration("history.order", "", pagekind.History, true, tr) == nil || s.ValidateConfiguration("other", "", pagekind.History, true, nil) != nil {
		t.Fatal("configuration guard")
	}
	scope, err := s.PlanScope(id, Plan{Target: "all"}, c, pagekind.History, nil, tr)
	if err != nil || scope == nil || !scope.HasChanges() {
		t.Fatal(err, scope)
	}
	after := s.WithScope(scope)
	view := after.ReferenceState(pagekind.History, "id", true, "")
	if view == nil || !view.Loading || view.HistoryPageID != "id" || after.ReferenceState(pagekind.File, "", false, "") != nil {
		t.Fatal(view)
	}
	q, all := scope.Refresh("all", s.Query(), pagekind.History, []string{"head"}, 400, true)
	if !all || q.Text != "" || q.Path != "" || !slices.Equal(q.Tips, []string{"head"}) || q.Limit != 400 || q.Skip != 0 {
		t.Fatal(q)
	}
	if untouched, err := s.PlanScope("other", Plan{}, c, pagekind.History, nil, nil); untouched != nil || err != nil {
		t.Fatal("unrelated command")
	}
}
