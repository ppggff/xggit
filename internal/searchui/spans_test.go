package searchui

import (
	"github.com/egoist/mygo/ui"
	"math"
	"testing"
	"unicode/utf8"
	"xggit/internal/searchview"
)

func contrast(a, b ui.Color) float64 {
	lum := func(c ui.Color) float64 {
		linear := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= .04045 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*linear(c.R) + .7152*linear(c.G) + .0722*linear(c.B)
	}
	x, y := lum(a), lum(b)
	if x < y {
		x, y = y, x
	}
	return (x + .05) / (y + .05)
}
func TestSpansPreserveUnicodeMergeByteRangesAndUseProjectedStyle(t *testing.T) {
	text := "a图bc"
	for _, dark := range []bool{false, true} {
		style := searchview.Style{MatchBackground: ui.Hex("#ffdc6e"), MatchText: ui.Hex("#28220c")}
		if dark {
			style.MatchBackground, style.MatchText = ui.Hex("#866700"), ui.Hex("#ffffff")
		}
		rendered := spans(text, []searchview.TextRange{{Start: 2, End: 3}, {Start: 3, End: 5}, {Start: -1, End: 2}}, style)
		joined := ""
		marked := 0
		for _, span := range rendered {
			if !utf8.ValidString(span.Text) {
				t.Fatal("split glyph", span)
			}
			joined += span.Text
			if span.Weight == 600 {
				marked++
				if span.Text != "图b" || contrast(span.Color, span.Background) < 4.5 {
					t.Fatal("invalid merged match or contrast", span)
				}
			}
		}
		if joined != text || marked != 1 {
			t.Fatal(rendered)
		}
	}
	style := searchview.Style{MatchBackground: ui.Hex("#7b14c2"), MatchText: ui.Hex("#ffffff")}
	painted := spans("abc", []searchview.TextRange{{Start: 1, End: 2}}, style)
	if painted[1].Color != style.MatchText || painted[1].Background != style.MatchBackground {
		t.Fatal("projected custom colors ignored")
	}
}

func TestNarrowResultRetainsCompleteHitAndOffsets(t *testing.T) {
	prefix := "前面的文本很长\t\t\t缓存查找："
	row := searchview.Row{Text: prefix + "Lookup() + Lookup()", Ranges: []searchview.TextRange{{Start: len(prefix), End: len(prefix) + 6}, {Start: len(prefix) + 11, End: len(prefix) + 17}}}
	parts := resultSpans(row, searchview.Style{}, 120)
	if len(parts) < 4 || !utf8.ValidString(parts[0].Text) || parts[0].Text[:3] != "…" || parts[1].Text != "Lookup" || parts[3].Text != "Lookup" || row.Ranges[0].Start != len(prefix) {
		t.Fatal(parts, row)
	}
	if wide := resultSpans(row, searchview.Style{}, 1200); wide[0].Text != prefix {
		t.Fatal(wide)
	}
	path, line := resultWidths(520)
	if path+line > 270 {
		t.Fatal(path, line)
	}
}
