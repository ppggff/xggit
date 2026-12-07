package blameui

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func displaySpans(text string, tokens []editor.Token, theme editor.Theme, tabSize int, whitespace bool) []ui.Span {
	spans := []ui.Span{}
	start := 0
	for _, token := range tokens {
		end := min(token.End, len(text))
		if end <= start {
			continue
		}
		style := theme.Tokens[token.Kind]
		weight := 0
		if style.Bold {
			weight = 700
		}
		spans = append(spans, ui.Span{Text: text[start:end], Color: theme.TokenColor(token.Kind), Italic: style.Italic, Weight: weight})
		start = end
	}
	if start < len(text) {
		spans = append(spans, ui.Span{Text: text[start:]})
	}
	column := 0
	tabSize = max(1, min(16, tabSize))
	for i := range spans {
		var out strings.Builder
		for _, r := range spans[i].Text {
			if r == '\t' {
				count := tabSize - column%tabSize
				if column >= 256 {
					count = 1
				}
				if whitespace {
					out.WriteRune('→')
					out.WriteString(strings.Repeat(" ", count-1))
				} else {
					out.WriteString(strings.Repeat(" ", count))
				}
				column += count
			} else {
				if r == ' ' && whitespace {
					out.WriteRune('·')
				} else {
					out.WriteRune(r)
				}
				column++
			}
		}
		spans[i].Text = out.String()
	}
	return spans
}
