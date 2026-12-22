package viewui

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

// TextRange is a UTF-8 byte range. HighlightedSpans expects ordered,
// non-overlapping ranges on rune boundaries.
type TextRange struct{ Start, End int }

// MatchExcerpt starts at the match to keep it visible in narrow columns.
func MatchExcerpt(text string, first TextRange) (string, TextRange) {
	return MatchExcerptAround(text, first, 0, 18)
}

// MatchExcerptAround keeps up to before and after runes beside the match.
func MatchExcerptAround(text string, first TextRange, before, after int) (string, TextRange) {
	start := first.Start
	for ; before > 0 && start > 0; before-- {
		_, size := utf8.DecodeLastRuneInString(text[:start])
		start -= size
	}
	singleLine := func(text string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return ' '
			}
			return r
		}, text)
	}
	prefix := strings.TrimLeft(singleLine(text[start:first.Start]), " ")
	if start > 0 {
		prefix = "…" + prefix
	}
	match := singleLine(text[first.Start:first.End])
	tail := text[first.End:]
	suffix := ""
	remaining := after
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

// SplitSpans divides text at a byte offset without changing its marks.
func SplitSpans(spans []ui.Span, at int) (before, after []ui.Span) {
	for _, span := range spans {
		switch {
		case at <= 0:
			after = append(after, span)
		case at >= len(span.Text):
			before = append(before, span)
		default:
			head, tail := span, span
			head.Text, tail.Text = span.Text[:at], span.Text[at:]
			before, after = append(before, head), append(after, tail)
		}
		at -= len(span.Text)
	}
	return before, after
}

// MatchedText keeps the query visible when an identifying path is shortened.
func MatchedText(c *ui.Context, text, query string, size float32, middle bool) ui.Element {
	box := ui.Row(c).MinWidth(0).Clip().Tooltip(text)
	box.Children(func() {
		shown := text
		var ranges []TextRange
		lower := strings.ToLower(text)
		needle := strings.ToLower(strings.TrimSpace(query))
		if start := strings.Index(lower, needle); needle != "" && start >= 0 {
			// Byte lengths can change on Unicode case folding.
			runes := []rune(text)
			first := utf8.RuneCountInString(lower[:start])
			end := first + utf8.RuneCountInString(needle)
			hit := TextRange{Start: len(string(runes[:first])), End: len(string(runes[:end]))}
			if middle && MiddleFit(c, text, box.Bounds().W, size) != text {
				shown, hit = MatchExcerpt(text, hit)
			}
			ranges = []TextRange{hit}
		} else if middle {
			shown = MiddleFit(c, text, box.Bounds().W, size)
		}
		ui.RichText(c, HighlightedSpans(shown, ranges, c.Theme().Accent, c.Theme().AccentText)...).FillWidth().FontSize(size).SingleLine().Ellipsis("…")
	})
	return box
}
