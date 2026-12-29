package history

import (
	"reflect"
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
		FindDisplay: {"history.find"}, BackgroundDisplay: {"history.background"}, ColumnsDisplay: {"history.columns"}, LocationCommand: {"history.latest", "history.locate"},
		LoadCommand: {"history.load"}, FoldCommand: {"history.fold"}, ScopeEdit: {"history.order", "history.scope", "history.condition.remove"},
		SearchCommand: {"history.search"}, InputsCommand: {"history.filter.add", "history.filters.clear"}, StepCommand: {"search.navigate"}, FileCommand: {"file.history.configure"},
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

func TestLocationChecksDoNotAskForDraftInExplicitModes(t *testing.T) {
	d := historyread.NewDraft().WithKind("提交 ID / 引用").WithText("main")
	for _, mode := range []string{"", "current", "new"} {
		p := Plan{Mode: mode}
		target, ok := p.SearchLocation(d)
		if ok != (mode == "") || p.MayLocate() != ok || ok && target.Target != "main" {
			t.Fatal(mode, ok, target)
		}
	}
}

func TestIdentityInputsMatchThePreviousTwoStageDraft(t *testing.T) {
	ptrIdentityText := func(s string) *string { return &s }
	for _, kind := range []string{"作者", "提交者"} {
		for _, path := range []string{"", "file.go"} {
			for _, submitted := range []*string{nil, ptrIdentityText(""), ptrIdentityText("<x+y@example.test>"), ptrIdentityText("甲 乙")} {
				base := gitread.Query{Kind: "提交", Text: "applied", Regexp: true, Follow: true, Path: path, Tips: []string{"start"}, Exact: []string{"pinned"}, Filters: []gitread.HistoryFilter{{Path: "visible"}}}
				d := historyread.NewDraft().WithText("draft").WithFilter(gitread.HistoryFilter{Path: "pending"})
				q := IdentityQuery(base, kind, "name")
				previous := d.Show(q)
				if submitted != nil {
					q = IdentityQuery(base, kind, *submitted)
					previous = previous.Show(q)
				}
				got, request := IdentityInputs(d, base, kind, "name", submitted)
				if got != previous || !reflect.DeepEqual(q, request) || d.Text() != "draft" || base.Text != "applied" || got.Filter().Path != "pending" || request.Regexp {
					t.Fatal(kind, path, got, previous, request, q)
				}
			}
		}
	}
}
