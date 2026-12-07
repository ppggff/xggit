package blameui

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"strings"
	"testing"
)

func TestDisplaySpansTabsAndWhitespace(t *testing.T) {
	theme := editor.DefaultTheme(ui.DarkTheme())
	spans := displaySpans("中\tword\tend", []editor.Token{{End: 4, Kind: editor.TokenComment}, {End: 8, Kind: editor.TokenKeyword}}, *theme, 4, false)
	var text strings.Builder
	for _, span := range spans {
		text.WriteString(span.Text)
	}
	if text.String() != "中   word    end" || spans[0].Color != theme.TokenColor(editor.TokenComment) {
		t.Fatal(text.String(), spans)
	}
	spans = displaySpans("\t x", nil, *theme, 8, true)
	if spans[0].Text != "→       ·x" {
		t.Fatal(spans)
	}
}
