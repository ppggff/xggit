package app

import (
	"encoding/json"
	"strings"
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/stdwidgets"
)

func TestBackgroundHistoryAnchorSurvivesRepeatedUndrawnRestores(t *testing.T) {
	a, _, p := operationFixture(t)
	id := func(s string) string { return strings.Repeat(s, 40) }
	base := []gitread.Commit{{OID: id("a"), Parents: []string{id("b")}}, {OID: id("b"), Parents: []string{id("c")}}, {OID: id("c")}}
	saved := savedPage{TopCommit: id("b"), Reading: &pageReading{History: stdwidgets.ListPosition{Row: 1, Offset: 3.25}}}
	for _, next := range []gitread.Commit{{OID: id("d"), Parents: []string{id("a")}}, {OID: id("e"), Parents: []string{id("d")}}} {
		base = append([]gitread.Commit{next}, base...)
		q := newPage(p.repo, "background", "history")
		q.timeline = q.timeline.WithCommits(base).WithGraph(graph.Build(base, nil))
		restoreHistoryReading(q, saved)
		// There is deliberately no view/layout pass before this checkpoint.
		data, err := json.Marshal(capturePage(q))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &saved); err != nil {
			t.Fatal(err)
		}
		if saved.TopCommit != id("b") || saved.Reading.History.Row != len(base)-2 || saved.Reading.History.Offset != 3.25 {
			t.Fatal("undrawn checkpoint lost its stable commit anchor", saved.TopCommit, saved.Reading.History)
		}
	}
	if len(a.commands.order) != 0 || len(a.operationStore().Snapshot()) != 0 {
		t.Fatal("snapshot/restore replayed user commands")
	}
}
