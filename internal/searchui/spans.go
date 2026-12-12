package searchui

import (
	"github.com/egoist/mygo/ui"
	"sort"
	"unicode/utf8"
	"xggit/internal/searchview"
)

// Byte ranges come from the accepted Git result. Normalize only for painting,
// preserving original text even when a POSIX match splits a UTF-8 glyph.
func spans(text string, ranges []searchview.TextRange, style searchview.Style) []ui.Span {
	if !utf8.ValidString(text) {
		return []ui.Span{{Text: text}}
	}
	normalized := make([]searchview.TextRange, 0, len(ranges))
	for _, r := range ranges {
		if r.Start < 0 || r.End > len(text) || r.Start >= r.End {
			continue
		}
		for r.Start > 0 && !utf8.RuneStart(text[r.Start]) {
			r.Start--
		}
		for r.End < len(text) && !utf8.RuneStart(text[r.End]) {
			r.End++
		}
		normalized = append(normalized, r)
	}
	sort.Slice(normalized, func(i, j int) bool { return normalized[i].Start < normalized[j].Start })
	merged := normalized[:0]
	for _, r := range normalized {
		if len(merged) > 0 && r.Start <= merged[len(merged)-1].End {
			merged[len(merged)-1].End = max(merged[len(merged)-1].End, r.End)
		} else {
			merged = append(merged, r)
		}
	}
	out := []ui.Span{}
	cursor := 0
	for _, r := range merged {
		if cursor < r.Start {
			out = append(out, ui.Span{Text: text[cursor:r.Start]})
		}
		out = append(out, ui.Span{Text: text[r.Start:r.End], Background: style.MatchBackground, Color: style.MatchText, Weight: 600, Radius: 2})
		cursor = r.End
	}
	if cursor < len(text) || len(out) == 0 {
		out = append(out, ui.Span{Text: text[cursor:]})
	}
	return out
}

// Shorten the painted prefix only. Keep all original byte offsets, later
// matches and the full source used by result actions intact.
func resultSpans(row searchview.Row, style searchview.Style, width float32) []ui.Span {
	parts := spans(row.Text, row.Ranges, style)
	if width <= 0 || len(parts) < 2 || parts[0].Weight != 0 {
		return parts
	}
	prefix := parts[0].Text
	// Reserve room for the hit, even for wide glyphs and tab indentation.
	budget := max(0, int(width/8)-utf8.RuneCountInString(parts[1].Text)-3)
	start := len(prefix)
	for start > 0 && budget > 0 {
		r, n := utf8.DecodeLastRuneInString(prefix[:start])
		cost := 1
		if r == '\t' {
			cost = 8
		} else if r > 127 {
			cost = 2
		}
		if cost > budget {
			break
		}
		start -= n
		budget -= cost
	}
	if start > 0 {
		parts[0].Text = "…" + prefix[start:]
	}
	return parts
}
