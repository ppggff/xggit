package history

import (
	"slices"
	"strings"
	"testing"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

func TestHistoryCommandPathsAndPanelRequirements(t *testing.T) {
	for path, commands := range map[CommandPath][]string{
		DisplayCommand: {"history.find", "history.background", "history.columns"}, LocationCommand: {"history.latest", "history.locate"},
		LoadCommand: {"history.load"}, FoldCommand: {"history.fold"}, ScopeEdit: {"history.order", "history.scope", "history.condition.remove"},
		InputsCommand: {"history.search", "history.filter.add", "history.filters.clear"}, StepCommand: {"search.navigate"}, FileCommand: {"file.history.configure"},
		MainCommand: {"history.main"}, IdentityCommand: {"identity.search"}, RelatedCommand: {"history.related.open"}, UnsupportedCommand: {"history.unknown"},
	} {
		for _, id := range commands {
			p := Plan{Command: id}
			if p.CommandPath() != path || IsOrder(id) != (id == "history.order") || path.Inline() != (path == FileCommand || path == FoldCommand) || path.RequiresClearPanel() != (path.Inline() || path == StepCommand) {
				t.Fatal(id, path)
			}
		}
	}
	if (Plan{Direction: "previous"}).StepDelta() != -1 || (Plan{}).StepDelta() != 1 {
		t.Fatal("step direction")
	}
	p := Plan{Command: "history.search"}
	code := &InputChange{after: historyread.Inputs{Kind: "版本代码"}}
	if p.CodeDestination(nil, pagekind.History) || !p.CodeDestination(code, pagekind.History) || p.CodeDestination(code, pagekind.Search) {
		t.Fatal("search destination")
	}
}

func TestHistoryIdentityAndRelatedKeepAppliedNames(t *testing.T) {
	c := gitread.Commit{OID: tip, Author: "Ada"}.WithIdentity(gitread.CommitIdentity{Email: "ada@example.test", Committer: "Lin", CommitterEmail: "lin@example.test"})
	for _, test := range []struct{ kind, name, label string }{{"author", "Ada", "作者"}, {"committer", "Lin", "提交者"}} {
		plan, err := (Plan{Kind: test.kind}).WithIdentityFrom(c)
		if err != nil || plan.Name != test.name || plan.Query == nil || *plan.Query != "<"+strings.ToLower(test.name)+"@example.test>" {
			t.Fatal(plan, err)
		}
		label, person, open := plan.IdentityRequest()
		if !open || label != test.label || person.Author != test.name || person.Identity().Committer != test.name {
			t.Fatal(label, person, open)
		}
	}
	if _, e := (Plan{}).WithIdentityFrom(gitread.Commit{}); e == nil {
		t.Fatal("missing person")
	}
	s := linear().WithQuery(gitread.Query{Tips: []string{tip}, Path: "file"})
	tab := s.IdentityTab(c, "作者", pagekind.File, nil, nil, nil, nil)
	if !tab.File || tab.Title != "作者 · Ada" || tab.Path != "file" || !slices.Equal(tab.Tips, []string{tip}) {
		t.Fatal(tab)
	}
	tab = s.IdentityTab(c, "提交者", pagekind.Blame, nil, nil, nil, func() string { return base })
	if tab.File || !slices.Equal(tab.Tips, []string{base}) {
		t.Fatal(tab)
	}
	tab = State{}.IdentityTab(c, "作者", pagekind.History, &gitread.Repo{Head: tip}, nil, nil, nil)
	if tab.Title != "作者 · Ada" {
		t.Fatal(tab)
	}
	r := Related{oid: tip, parent: mid}
	if !r.Empty() || r.NoMatches(feature.LifecycleSummary{References: 2}).Phase != "no-matches" {
		t.Fatal("missing references")
	}
	r.names = []string{"refs/heads/main"}
	next := s.WithRelated(r)
	if r.Empty() || next.ReferenceMode() != "selected" || !next.Included()[r.names[0]] || s.Included()[r.names[0]] {
		t.Fatal("shared names")
	}
	first, second, pair, exact := r.Anchor(gitread.Comparison{})
	if first != tip || second != tip || pair.New != tip || pair.Old != mid || !slices.Equal(exact, []string{tip}) {
		t.Fatal(first, second, pair, exact)
	}
	title, notice := r.Description(func(s string) string { return s }, func(string) string { return "short" })
	if !strings.Contains(title, "short") || !strings.Contains(notice, tip) {
		t.Fatal(title, notice)
	}
}
