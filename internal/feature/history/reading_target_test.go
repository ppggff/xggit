package history

import (
	"testing"
	"xggit/internal/cmdkernel"
)

func TestReadingTargetOnlyAppliesPresentHistoryFields(t *testing.T) {
	target := cmdkernel.Target{Revision: "fixed"}
	SetReadingTarget(&target, nil, "ignored", nil, nil)
	if target.Revision != "fixed" || len(target.Facts) != 0 {
		t.Fatal(target)
	}
	g := GraphSummary{}
	load := &Load{window: Window{Start: 12, Loaded: 34}}
	SetReadingTarget(&target, &g, "fold", load, &ScopeChange{target: "refs/heads/topic"})
	if target.Revision != "fold" || target.Reference != "refs/heads/topic" || GraphFact.In(target) != &g || *HistoryWindowFact.In(target) != load.Window() {
		t.Fatal(target)
	}
}
