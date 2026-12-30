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
	p.installPageState(p.WithID("fold"))
	p.timeline = p.timeline.WithCommits([]gitread.Commit{
		{OID: "merge", Parents: []string{"left", "right"}},
		{OID: "left", Parents: []string{"base"}},
		{OID: "right", Parents: []string{"base"}},
		{OID: "base"}, {OID: "a"}, {OID: "b"}, {OID: "c"}, {OID: "d"}, {OID: "e"},
	})
	for i := range 20 {
		p.timeline = p.timeline.WithCommits(append(p.timeline.Commits(), gitread.Commit{OID: fmt.Sprintf("tail-%02d", i)}))
	}
	full := graph.BuildIndexed(p.timeline.Commits(), nil)
	p.timeline = p.timeline.WithCanFold(map[string]bool{"merge": true, "right": true, "a": false, "stale": true})
	p.timeline = p.timeline.WithFolds(map[string]bool{"merge": true, "b": true, "unknown": true})
	folded := graph.BuildIndexed(p.timeline.Commits(), map[string]bool{"merge": true})
	if len(folded.Rows) >= p.timeline.Len() {
		t.Fatal("expected hidden side branch")
	}
	a.commandPanel.State = a.commandPanel.WithForm(a.commandPanel.ID(), map[string]string{"page": p.ID()})
	for _, layout := range []graph.Layout{full, folded, full.CloneRows(), graph.BuildPublished(p.timeline.Commits(), nil), {}} {
		p.timeline = p.timeline.WithGraph(layout)
		for _, q := range []string{"", "merge", "rg", "e", "b", "stale", "unknown", "a"} {
			a.commandPanel.State = a.commandPanel.WithField("target", q)
			got := a.commandSuggestions("history.fold", "target").IDs
			want := allParameterSuggestions([]string{"merge", "right", "b"}, q)
			if !slices.Equal(got, want) || (got == nil) != (want == nil) {
				t.Fatal(q, got, want)
			}
		}
	}
	p.timeline = p.timeline.WithGraph(full)
	p.timeline = p.timeline.WithCommits(slices.Clone(p.timeline.Commits()))
	{
		nextCommits := p.timeline.Commits()
		nextCommits[2].OID = "new"
		p.timeline = p.timeline.WithCommits(nextCommits)
	}
	{
		nextCanFold := p.timeline.CanFold()
		nextCanFold["new"] = true
		p.timeline = p.timeline.WithCanFold(nextCanFold)
	}
	a.commandPanel.State = a.commandPanel.WithField("target", "")
	if got := a.commandSuggestions("history.fold", "target").IDs; !slices.Equal(got, []string{"b", "merge", "new"}) {
		t.Fatal("used stale positions", got)
	}
}
