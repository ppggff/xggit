package app

import (
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

func TestHistoryProjectionReusesOnlySameGenerationRowPositions(t *testing.T) {
	a := stateScaleFixture("history", 4)
	p := a.current().current()
	p.graph = graph.BuildIndexed(p.commits, nil)
	first := historyProjectionToken(p)
	before := historyProjection(p).index
	if historyProjectionToken(p) != first {
		t.Fatal("unchanged projection token advanced")
	}
	p.historyJob.seq++
	second := historyProjectionToken(p)
	if second == first || historyProjection(p).index != before {
		t.Fatal("sequence must renew the token without replacing unchanged rows")
	}
	next := append([]gitread.Commit(nil), p.commits...)
	next[0], next[3] = next[3], next[0]
	p.commits = next
	p.graph = graph.BuildIndexed(next, nil)
	if historyProjectionToken(p) == second {
		t.Fatal("new layout accepted the old token")
	}
	if i, ok := historyProjection(p).index.Lookup(next[0].OID); !ok || i != 0 {
		t.Fatal("current order lost")
	}
	if i, ok := before.Lookup(next[0].OID); !ok || i != 3 {
		t.Fatal("new generation rewrote the old index")
	}
}
