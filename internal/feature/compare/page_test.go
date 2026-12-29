package compare

import (
	"strings"
	"testing"
	"xggit/internal/gitread"
)

func TestDetailsDuringVisitDoNotRebuildThePair(t *testing.T) {
	var s State
	if !s.WithVisit(Visit{}).HasDetails(nil) || s.HasDetails(func() Page { return Page{} }) {
		t.Error("visit or empty")
	}
	if !s.HasDetails(func() Page {
		return Page{Pair: true, Target: gitread.Comparison{Old: strings.Repeat("a", 40), New: strings.Repeat("b", 64)}}
	}) {
		t.Error("explicit pair")
	}
}

func TestExplicitCommitsUseOneDisplayedPair(t *testing.T) {
	p := Page{Pair: true, Target: gitread.Comparison{Old: strings.Repeat("a", 40), New: strings.Repeat("b", 40)}}
	p.Commit = gitread.Commit{OID: p.Target.New, Message: "new"}
	p.State.ends[0] = gitread.Commit{OID: p.Target.Old, Message: "old"}
	if pair, ok := p.ExplicitCommits(); !ok || pair[0].Message != "old" || pair[1].Message != "new" {
		t.Fatal(pair, ok)
	}
	p.State = p.State.WithVisit(Visit{})
	if pair, ok := p.ExplicitCommits(); ok || pair[0].OID != "" || pair[1].OID != "" {
		t.Fatal(pair, ok)
	}
}
