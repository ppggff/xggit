package app

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyview"
)

func TestGraphViewportRevealPublishesOnlyScalarRequest(t *testing.T) {
	p := newPage(&gitread.Repo{}, "history", "history")
	{
		nextGraph := p.timeline.Graph()
		nextGraph.Lanes = 103
		p.timeline = p.timeline.WithGraph(nextGraph)
	}
	{
		nextGraph := p.timeline.Graph()
		nextGraph.Rows = []graph.Row{{Commit: &gitread.Commit{OID: "a"}, Lane: 90}}
		p.timeline = p.timeline.WithGraph(nextGraph)
	}
	p.timeline = p.timeline.WithRow(0)
	p.graphViewport = 140
	a := &App{prefs: defaults()}
	a.prefs.GraphLaneSpacing = 40
	version := p.historyGraphReadingVersion
	a.revealGraphLane(p)
	x := historyview.GraphInset + 40*90 - p.timeline.GraphX()
	if x != p.graphViewport-historyview.GraphTail || p.historyGraphReadingVersion != version+1 {
		t.Fatal("selected node not revealed", x, p.timeline.GraphX())
	}
	{
		nextGraph := p.timeline.Graph()
		nextGraph.Rows[0].Lane = 0
		p.timeline = p.timeline.WithGraph(nextGraph)
	}
	a.revealGraphLane(p)
	if p.timeline.GraphX() != 0 {
		t.Fatal("did not return to first lane")
	}
}
