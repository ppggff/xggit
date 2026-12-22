package viewui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSplitSpansKeepsTextAndMarks(t *testing.T) {
	mark := ui.Color{R: 9, A: 255}
	spans := HighlightedSpans("修复 Ann <ann@example.test>", []TextRange{{Start: 7, End: 15}}, mark, mark)
	for _, at := range []int{0, 7, 11, 15, 99} {
		before, after := SplitSpans(spans, at)
		head, tail, marked := "", "", ""
		for _, span := range before {
			head += span.Text
		}
		for _, span := range after {
			tail += span.Text
		}
		for _, span := range append(before, after...) {
			if span.Background == mark {
				marked += span.Text
			}
		}
		if head+tail != "修复 Ann <ann@example.test>" || len(head) != min(at, len(head+tail)) || marked != "Ann <ann" {
			t.Fatal(at, head, tail, marked)
		}
	}
}
