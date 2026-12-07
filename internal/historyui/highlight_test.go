package historyui

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/historyview"
)

func TestHistoryHighlightPreservesInheritedSelectionAndUnicodeRanges(t *testing.T) {
	bg, fg := ui.Hex("#102030"), ui.Hex("#abcdef")
	spans := historySpans("a你好z", []historyview.TextRange{{Start: 2, End: 3}, {Start: 4, End: 7}, {Start: -1, End: 2}, {Start: 1, End: 99}}, bg, fg)
	if len(spans) != 3 || spans[0].Text != "a" || spans[0].Color != (ui.Color{}) || spans[1].Text != "你好" || spans[1].Background != bg || spans[1].Color != fg || spans[1].Weight != 600 || spans[2].Text != "z" || spans[2].Color != (ui.Color{}) {
		t.Fatal("highlight changed original selected-text palette or UTF8", spans)
	}
}
