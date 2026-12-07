package viewui

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// TextRange is a UTF-8 byte range. HighlightedSpans expects ordered,
// non-overlapping ranges on rune boundaries.
type TextRange struct{ Start, End int }

// MatchExcerpt starts at the match to keep it visible in narrow columns.
func MatchExcerpt(text string, first TextRange) (string, TextRange) {
	prefix := ""
	if first.Start > 0 {
		prefix = "…"
	}
	singleLine := func(text string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return ' '
			}
			return r
		}, text)
	}
	match := singleLine(text[first.Start:first.End])
	tail := text[first.End:]
	suffix := ""
	remaining := 18
	for i := range tail {
		if remaining == 0 {
			tail, suffix = tail[:i], "…"
			break
		}
		remaining--
	}
	return prefix + match + singleLine(tail) + suffix, TextRange{Start: len(prefix), End: len(prefix) + len(match)}
}

func HighlightedSpans(text string, ranges []TextRange, background, foreground ui.Color) []ui.Span {
	var spans []ui.Span
	end := 0
	for _, r := range ranges {
		if r.Start < end || r.End > len(text) || r.End <= r.Start {
			continue
		}
		if r.Start > end {
			spans = append(spans, ui.Span{Text: text[end:r.Start]})
		}
		spans = append(spans, ui.Span{Text: text[r.Start:r.End], Weight: 600, Color: foreground, Background: background})
		end = r.End
	}
	if end < len(text) {
		spans = append(spans, ui.Span{Text: text[end:]})
	}
	return spans
}
