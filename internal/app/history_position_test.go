package app

import (
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

func TestHistoryProjectionReusesOnlySameGenerationRowPositions(t *testing.T) {
	a := stateScaleFixture("history", 4)
	p := a.current().current()
	p.timeline = p.timeline.WithGraph(graph.BuildIndexed(p.timeline.Commits(), nil))
	first := historyProjectionToken(p)
	before := historyProjection(p).Index()
	if historyProjectionToken(p) != first {
		t.Fatal("unchanged projection token advanced")
	}
	p.primaryJob.Seq++
	second := historyProjectionToken(p)
	if second == first || historyProjection(p).Index() != before {
		t.Fatal("sequence must renew the token without replacing unchanged rows")
	}
	next := append([]gitread.Commit(nil), p.timeline.Commits()...)
	next[0], next[3] = next[3], next[0]
	p.timeline = p.timeline.WithCommits(next)
	p.timeline = p.timeline.WithGraph(graph.BuildIndexed(next, nil))
	if historyProjectionToken(p) == second {
		t.Fatal("new layout accepted the old token")
	}
	if i, ok := historyProjection(p).Index().Lookup(next[0].OID); !ok || i != 0 {
		t.Fatal("current order lost")
	}
	if i, ok := before.Lookup(next[0].OID); !ok || i != 3 {
		t.Fatal("new generation rewrote the old index")
	}
}
