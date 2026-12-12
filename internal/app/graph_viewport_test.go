package app

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyview"
)

func TestGraphViewportRevealPublishesOnlyScalarRequest(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	p.graph.Lanes = 103
	p.graph.Rows = []graph.Row{{Commit: &gitread.Commit{OID: "a"}, Lane: 90}}
	p.row = 0
	p.graphViewport = 140
	a := &App{prefs: defaults()}
	a.prefs.GraphLaneSpacing = 40
	version := p.historyGraphReadingVersion
	a.revealGraphLane(p)
	x := historyview.GraphInset + 40*90 - p.graphX
	if x != p.graphViewport-historyview.GraphTail || p.historyGraphReadingVersion != version+1 {
		t.Fatal("selected node not revealed", x, p.graphX)
	}
	p.graph.Rows[0].Lane = 0
	a.revealGraphLane(p)
	if p.graphX != 0 {
		t.Fatal("did not return to first lane")
	}
}
