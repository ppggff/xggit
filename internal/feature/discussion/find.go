package discussion

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/viewui"
)

func SearchMatch(entry collaboration.Entry, query string) collaborationview.TodoSearchMatch {
	if digits, ok := strings.CutPrefix(strings.TrimSpace(query), "#"); ok {
		if n, err := strconv.ParseUint(digits, 10, 64); err == nil && n > 0 && n == entry.PublicNumber {
			return collaborationview.TodoSearchMatch{Number: []viewui.TextRange{{Start: 0, End: len(strconv.FormatUint(n, 10)) + 1}}}
		}
	}
	query = strings.ToLower(query)
	title := MatchRanges(entry.Title, query, -1)
	tag := MatchRanges(entry.Tag, query, -1)
	match := collaborationview.TodoSearchMatch{Title: title, Tag: tag}
	if len(title) > 0 && utf8.RuneCountInString(entry.Title[:title[0].Start]) <= 28 {
		return match
	}
	// The first visible column also shows body, hash and far-right matches.
	setExcerpt := func(field string, ranges []viewui.TextRange) bool {
		if len(ranges) == 0 {
			return false
		}
		snippet, excerpt := viewui.MatchExcerpt(field, ranges[0])
		match.Snippet = snippet + " · " + entry.Title
		match.Excerpt = []viewui.TextRange{excerpt}
		return true
	}
	if setExcerpt(entry.Title, title) || setExcerpt(entry.Body, MatchRanges(entry.Body, query, 1)) ||
		setExcerpt(entry.Tag, tag) || setExcerpt(entry.Anchor.OID, MatchRanges(entry.Anchor.OID, query, 1)) {
		return match
	}
	combined := entry.Title + " " + entry.Body + " " + entry.Tag + " " + entry.Anchor.OID
	setExcerpt(combined, MatchRanges(combined, query, 1))
	return match
}

// The published entry index uses strings.ToLower. Convert its byte offsets
// in one pass, even where the UTF-8 width of a lowercase rune differs.
func MatchRanges(text, query string, limit int) []viewui.TextRange {
	if query == "" {
		return nil
	}
	lower := strings.ToLower(text)
	sameOffsets := lower == text || len(lower) == len(text) && len(text) == utf8.RuneCountInString(text)
	original, normalized := 0, 0
	sourceOffset := func(offset int) int {
		if sameOffsets {
			return offset
		}
		for normalized < offset && original < len(text) {
			r, width := utf8.DecodeRuneInString(text[original:])
			original += width
			normalized += utf8.RuneLen(unicode.ToLower(r))
		}
		return original
	}
	var ranges []viewui.TextRange
	for offset := 0; offset < len(lower) && len(ranges) != limit; {
		found := strings.Index(lower[offset:], query)
		if found < 0 {
			break
		}
		start := offset + found
		offset = start + len(query)
		ranges = append(ranges, viewui.TextRange{Start: sourceOffset(start), End: sourceOffset(offset)})
	}
	return ranges
}

func prepareFind(h Host, p Page, view *View, r collaboration.Request) error {
	switch r.Kind {
	case "find-mode":
		if r.Target != "filter" && r.Target != "locate" {
			return fmt.Errorf("未知 Todo 搜索模式")
		}
		view.Find.Enabled = r.Target == "locate"
		view.FindReveal = 0
	case "find-query":
		switch r.Target {
		case "locate":
			view.Find.Enabled = true
		case "":
		default:
			return fmt.Errorf("未知 Todo 搜索模式")
		}
		if !view.Find.Enabled {
			return fmt.Errorf("请先开启 Todo 定位模式")
		}
		if r.Title != view.Find.Query {
			view.Find.Query, view.Find.Current, view.FindReveal = r.Title, "", 0
		}
	case "find-move":
		if !view.Find.Enabled || r.Target != "next" && r.Target != "previous" {
			return fmt.Errorf("请指定 Todo 定位方向")
		}
		v := view.List()
		hit := h.FindHits(v).Step(view.Find.Current, r.Target)
		view.Find.Current = hit.ID
		view.FindReveal = 0
		if hit.Row >= 0 {
			view.FindReveal = p.FindSerial + 1
		}
	}
	return nil
}
