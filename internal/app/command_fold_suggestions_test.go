package app

import (
	"fmt"
	"slices"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

func TestFoldSuggestionsUseAllAndOnlyCurrentCommits(t *testing.T) {
	a := stateScaleFixture("history", 0)
	p := a.current().current()
	p.id = "fold"
	p.commits = []gitread.Commit{
		{OID: "merge", Parents: []string{"left", "right"}},
		{OID: "left", Parents: []string{"base"}},
		{OID: "right", Parents: []string{"base"}},
		{OID: "base"}, {OID: "a"}, {OID: "b"}, {OID: "c"}, {OID: "d"}, {OID: "e"},
	}
	for i := range 20 {
		p.commits = append(p.commits, gitread.Commit{OID: fmt.Sprintf("tail-%02d", i)})
	}
	full := graph.BuildIndexed(p.commits, nil)
	p.canFold = map[string]bool{"merge": true, "right": true, "a": false, "stale": true}
	p.folds = map[string]bool{"merge": true, "b": true, "unknown": true}
	folded := graph.BuildIndexed(p.commits, map[string]bool{"merge": true})
	if len(folded.Rows) >= len(p.commits) {
		t.Fatal("expected hidden side branch")
	}
	a.commands.panel.values = map[string]string{"page": p.id}
	for _, layout := range []graph.Layout{full, folded, full.CloneRows(), graph.BuildPublished(p.commits, nil), {}} {
		p.graph = layout
		for _, q := range []string{"", "merge", "rg", "e", "b", "stale", "unknown", "a"} {
			a.commands.panel.values["target"] = q
			got := a.commandSuggestions("history.fold", "target")
			want := allParameterSuggestions([]string{"merge", "right", "b"}, q)
			if !slices.Equal(got, want) || (got == nil) != (want == nil) {
				t.Fatal(q, got, want)
			}
		}
	}
	p.graph = full
	p.commits = slices.Clone(p.commits)
	p.commits[2].OID = "new"
	p.canFold["new"] = true
	a.commands.panel.values["target"] = ""
	if got := a.commandSuggestions("history.fold", "target"); !slices.Equal(got, []string{"b", "merge", "new"}) {
		t.Fatal("used stale positions", got)
	}
}
