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
