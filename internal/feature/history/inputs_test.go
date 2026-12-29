package history

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/workspacesnapshot"
)

func TestInputsStayIndependentOfAppliedAndPendingRead(t *testing.T) {
	q := gitread.Query{Text: "old", Kind: "提交", Tips: []string{tip}, Path: "a"}
	live := linear().WithQuery(q).WithDraft(historyread.NewDraft().WithText("old")).WithFind(workspacesnapshot.AppListFind{Enabled: true})
	c := Conditions{History: true, Table: true, Editable: true}
	text := "needle"
	v, err := live.PrepareInputs("history.search", Plan{Query: &text, Kind: "message"}, c, q)
	if err != nil {
		t.Fatal(err)
	}
	text = "overwritten"
	q.Tips[0] = side
	v.Request().Tips[0] = side
	if !v.Matches(live) || v.Matches(live.WithQuery(q)) || v.Matches(live.WithDraft(historyread.NewDraft())) || v.Request().Tips[0] != tip || v.Request().Text != "needle" || v.Text() != "needle" || v.Kind() != "提交信息" || v.Regexp() {
		t.Fatal("changed input before publication", v)
	}
	if _, _, changed := v.Targets(); !changed {
		t.Fatal("missing effect")
	}
	started := live.EditedInputs(v, true)
	if started.Find().Enabled || started.Criteria().Text != "old" || started.Draft().Text() != "needle" || live.Draft().Text() != "old" || !live.Find().Enabled {
		t.Fatal("draft and applied conflated")
	}
	edited := started.WithDraft(started.Draft().WithText("keep typing")).WithGraphX(120)
	result := historyread.WindowResult{Commits: []gitread.Commit{{OID: base}}, More: true, Foldable: map[string]bool{tip: true}}
	installed := edited.Installed(v.Request(), Filter{Query: v.Request(), ReferenceMode: "all"}, started.Draft()).Published(result)
	if installed.Criteria().Text != "needle" || installed.Draft().Text() != "keep typing" || installed.GraphX() != 120 || installed.AppliedFilter().Query.Text != "needle" || installed.Len() != 1 || !installed.More() || !installed.Foldable(tip) || live.Len() != 3 {
		t.Fatal("late result lost newer edits")
	}
	if _, err := live.PrepareInputs("history.search", Plan{}, Conditions{History: true}, q); err == nil {
		t.Fatal("accepted input while reading")
	}
	if _, err := live.PrepareInputs("history.filter.add", Plan{Path: "b"}, Conditions{Search: true}, q); err == nil {
		t.Fatal("accepted path in code search")
	}
	add, err := live.PrepareInputs("history.filter.add", Plan{Path: "b"}, c, live.Query())
	if err != nil || add.Request().Text != "old" || len(add.Request().Filters) != 2 || add.Request().Filters[0].Path != "a" || add.Request().Filters[1].Path != "b" || live.EditedInputs(add, false).Draft().Text() != "old" {
		t.Fatal("add filter", add, err)
	}
	c.File = true
	clear, err := live.PrepareInputs("history.filters.clear", Plan{}, c, add.Request())
	if err != nil || clear.Request().Path != "a" || clear.Request().Text != "" || len(clear.Request().Filters) > 0 {
		t.Fatal("file path cleared", clear, err)
	}
}
func TestTermEditsUseAppliedTermsAndRejectAmbiguousArguments(t *testing.T) {
	text := "new"
	for _, args := range []Plan{{Scope: "effective"}, {Scope: "effective", Mode: "replace", Query: &text}, {Scope: "effective", Mode: "append", Query: &text, Kind: "message"}, {Mode: "exclude", Join: "or"}, {Mode: "join", Scope: "effective", Target: "0"}, {Mode: "remove", Scope: "effective", Target: "0", Query: &text}} {
		if args.ValidateEdit() == nil {
			t.Fatal("accepted incompatible edit", args)
		}
	}
	for _, args := range []Plan{{Mode: "join", Target: "0"}, {Scope: "effective", Mode: "remove", Target: "0"}, {Mode: "append", Scope: "effective", Query: &text, Join: "or"}} {
		if err := args.ValidateEdit(); err != nil {
			t.Fatal(args, err)
		}
	}
	s := State{}.WithQuery(gitread.Query{Text: "old", Kind: "提交"}).WithDraft(historyread.NewDraft().WithKind("版本代码"))
	c := Conditions{History: true, Editable: true}
	if s.CheckSearch(Plan{}, c) == nil || s.CheckSearch(Plan{Mode: "append"}, c) != nil || s.CheckSearch(Plan{Mode: "append"}, Conditions{Search: true}) == nil {
		t.Fatal("term edit followed draft kind")
	}
	v, err := s.PrepareInputs("history.search", Plan{Mode: "append", Query: &text, Kind: "author"}, c, s.Query())
	if err != nil {
		t.Fatal(err)
	}
	if terms := v.Request().Terms(); len(terms) != 2 || terms[0].Text != "old" || terms[1].Text != "new" || terms[1].Kind != "作者" || v.Kind() != gitread.ExpressionKind {
		t.Fatal(terms)
	}
	fields := map[string]string{"scope": "effective", "mode": "append"}
	if !SearchField("query", fields) || !SearchField("join", fields) || SearchField("target", fields) || SearchField("regexp", fields) {
		t.Fatal("form contract")
	}
	fields["scope"] = ""
	if !SearchField("kind", fields) || !SearchField("regexp", fields) || FindField("kind", fields) || FindField("regexp", fields) || !FindField("query", fields) {
		t.Fatal("search and find field ownership")
	}
}
func TestScopeUsesLiveRefsForAddAndAllowsStaleRemoval(t *testing.T) {
	const a, b = "refs/heads/main", "refs/heads/topic"
	refs := []gitread.Ref{{Name: a, Kind: "branch", OID: tip}, {Name: b, Kind: "branch", OID: mid}, {Name: "refs/tags/tree", Kind: "tag", TargetType: "tree", OID: side}}
	c := Conditions{Dynamic: true}
	s := State{}.WithReferenceMode("all")
	change := func(state State, mode, target string) State {
		t.Helper()
		v, err := state.PrepareScope("history.scope", ScopeRequest{Mode: mode, Target: target}, c, true, nil, refs)
		if err != nil || v.Target() != target {
			t.Fatal(mode, v, err)
		}
		return state.WithScope(v)
	}
	only := change(s, "only", a)
	both := change(only, "include", b)
	hidden := change(both, "hide", a)
	restored := change(hidden, "restore", a)
	if only.ReferenceMode() != "selected" || only.IncludedCount() != 1 || !only.Includes(a) || s.Includes(a) || !hidden.Excludes(a) || hidden.Includes(a) || !hidden.Includes(b) || !restored.Scope().equal(both.Scope()) || !change(hidden, "all", "").Scope().equal(s.Scope()) {
		t.Fatal("incorrect reference delta")
	}
	v, err := only.PrepareScope("history.condition.remove", ScopeRequest{Target: "include:" + a}, c, true, []string{"path:a", "include:" + a}, nil)
	if err != nil || !v.OnlyReferences() || !v.HasChanges() || !slices.Equal(v.Removed(), []string{"include:" + a}) || only.WithScope(v).ReferenceMode() != "all" {
		t.Fatal(v, err)
	}
	v.Removed()[0] = "other"
	if v.Removed()[0] != "include:"+a {
		t.Fatal("condition alias")
	}
	no := false
	for _, a := range []ScopeRequest{{Mode: "only", Target: "main"}, {Mode: "include", Target: "refs/heads/gone"}, {Mode: "hide", Target: "refs/tags/tree"}, {Mode: "all", Target: a}, {Mode: "only", Target: a, Enabled: &no}, {Mode: "unknown", Target: a}} {
		if _, err := s.PrepareScope("history.scope", a, c, true, nil, refs); err == nil {
			t.Fatal("bad scope accepted", a)
		}
	}
	repo := &gitread.Repo{Head: base}
	ws := []gitread.Worktree{{Head: mid}, {Head: side}}
	if tips := s.ReferenceTips(repo, refs, ws); !slices.Equal(tips, []string{tip, mid, side, base}) {
		t.Fatal(tips)
	}
	r := hidden.WithAppliedFilter(&Filter{ReferenceMode: "selected", Included: only.Included()}).AppliedRange(false)
	delete(r.Included(), a)
	if !r.Dynamic() || !slices.Equal(r.Resolve(repo, refs, ws).Tips, []string{tip}) || r.Starting(gitread.Query{Skip: 9}, 12).Query().Skip != 0 || r.Starting(gitread.Query{}, 12).Query().Limit != 12 || s.AppliedRange(true).Dynamic() {
		t.Fatal("overwrote installed scope")
	}
	names := map[string]bool{}
	for i := range 132 {
		names[fmt.Sprintf("ref-%03d", i)] = true
	}
	summary := SummarizeScope(names, map[string]bool{strings.Repeat("long", 3000): true})
	delete(names, "ref-131")
	if len(summary.Included) != 128 || summary.IncludedOmitted != 4 || summary.HiddenOmitted != 1 || summary.Included[0] != "ref-000" || summary.Key == SummarizeScope(names, nil).Key {
		t.Fatal("unbounded summary or incomplete key")
	}
}
func TestLoadNeedsMoreOrAMissingPrefix(t *testing.T) {
	s := linear().WithStart(5)
	c := Conditions{History: true, Start: 5}
	if _, err := s.PrepareLoad(c, "next", nil); err == nil {
		t.Fatal("nonexistent suffix")
	}
	v, err := s.PrepareLoad(c, "all", nil)
	if err != nil || !v.Matches(s, nil) || v.Matches(s.WithStart(0), nil) || v.Matches(s.WithQuery(gitread.Query{Text: "new"}), nil) || v.Window().Loaded != 3 || v.Window().Start != 5 {
		t.Fatal(v, err)
	}
	if all, err := v.Continue(s, nil, c, "all", false, func() bool { return true }); err != nil || !all {
		t.Fatal(all, err)
	}
	if _, err := v.Continue(s, nil, c, "next", false, nil); err == nil {
		t.Fatal("invalid next")
	}
	if _, err := v.Continue(s, nil, c, "all", false, func() bool { return false }); err == nil {
		t.Fatal("stale owner")
	}
	for _, bad := range []Conditions{{}, {History: true, Busy: true, More: true}, {History: true, Restoring: true, More: true}, {History: true}} {
		if _, err := s.PrepareLoad(bad, "all", nil); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestSearchStepsAndIdentityTabsUseTheAppliedWindow(t *testing.T) {
	s := linear().WithQuery(gitread.Query{Text: "needle", Kind: "提交信息", Order: "date", Skip: 2, Limit: 1, Follow: true}).WithDraft(historyread.NewDraft().WithKind("版本代码").WithText("code")).WithRow(2).WithMore(true)
	if text, kind, re := s.ShownSearch(); text != "needle" || kind != "提交信息" || re || !s.Highlights("subject") || s.Highlights("author") {
		t.Fatal("mixed drafts", text, kind, re)
	}
	if _, load, err := s.Step(1); err != nil || !load {
		t.Fatal("needed continuation")
	}
	if id, load, err := s.Step(-1); err != nil || load || id != mid {
		t.Fatal(id, load, err)
	}
	if id, _, _ := s.WithRow(-1).Step(-1); id != tip {
		t.Fatal(id)
	}
	if id, _, _ := s.WithMore(false).Step(1); id != base {
		t.Fatal(id)
	}
	if _, _, err := (State{}).Step(1); err == nil {
		t.Fatal("no rows")
	}
	q := s.ExactQuery([]gitread.Commit{s.Commit(1), s.Commit(2)})
	if !slices.Equal(q.Exact, []string{mid, base}) || q.Order != "date" || !slices.Equal(q.Exact, q.Tips) {
		t.Fatal(q)
	}
	q.Exact[0] = tip
	if q.Tips[0] != mid {
		t.Fatal("exact and visible tips alias")
	}
	original := s.WithAppliedFilter(&Filter{ReferenceMode: "selected", Included: map[string]bool{"keep": true, "drop": false}})
	tips := []string{tip}
	next := State{}.ForIdentity(original.AppliedRange(false), tips)
	tips[0] = mid
	if !next.Follow() || next.Criteria().Limit != 0 || next.Criteria().Skip != 0 || next.Tip(0) != tip || next.ReferenceMode() != "selected" || !next.Includes("keep") || next.IncludedCount() != 1 || next.Loaded() {
		t.Fatal(next)
	}
	co := gitread.Commit{Author: "author"}.WithIdentity(gitread.CommitIdentity{Committer: "committer"})
	if name, _ := Identity(co, "提交者"); name != "committer" {
		t.Fatal(name)
	}
	if name, _ := Identity(co, "作者"); name != "author" {
		t.Fatal(name)
	}
	if v := IdentityQuery(gitread.Query{Regexp: true}, "作者", "X"); v.Regexp || v.Text != "X" || v.Kind != "作者" {
		t.Fatal(v)
	}
}
