package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/viewui"
)

func (a *App) projectTodoFind(c *ui.Context, s *session, p *page, m *collaborationview.Model) {
	v := p.todoListValue()
	m.LocateMode, m.LocateQuery, m.LocateReveal = v.Find.Enabled, v.Find.Query, v.FindReveal
	projection := s.collaborationProjection
	indexKey := ""
	if v.Branch != "" {
		indexKey = a.collaborationIndexKeyForProjection(s, p, projection)
	}
	result := p.todoFindResults(projection, m.Entries, v, indexKey)
	m.SearchMatches = result.matches
	if v.Find.Enabled {
		m.LocateIndex, m.LocateCount = listFindCount(result.hits, v.Find.Current)
		if m.LocateIndex > 0 {
			m.LocateTarget = v.Find.Current
		}
	}
	bg, fg := searchThemeColors(c.Theme().Dark)
	m.MatchBackground, m.MatchText = a.themeColor("search.match.background", bg), a.themeColor("search.match.text", fg)
}

func (v todoPageState) listQuery() string {
	if v.Find.Enabled {
		return ""
	}
	return v.Query
}

func (p *page) todoListRows(projection *collaborationProjection, v todoPageState, indexKey string) ([]collaboration.Entry, string) {
	rows := p.collaborationRows.rows(projection, v.listQuery(), v.Filter, v.Tag)
	if v.Branch == "" {
		return rows, ""
	}
	cache := p.collaborationIndex
	if !cache.ready || cache.key != indexKey {
		if cache.err != "" {
			return []collaboration.Entry{}, cache.err + "；请刷新重试"
		}
		return []collaboration.Entry{}, "正在检查分支归属…"
	}
	return slices.DeleteFunc(rows, func(entry collaboration.Entry) bool {
		return entry.Kind != "todo" && !cache.matches[entry.Anchor.OID]
	}), cache.err
}

type todoFindKey struct {
	projection                        *collaborationProjection
	generation                        uint64
	query, status, tag, branch, index string
	locate, ready                     bool
}

type todoFindCache struct {
	key     todoFindKey
	hits    []listFindHit
	matches map[string]collaborationview.TodoSearchMatch
}

func (p *page) todoFindResults(projection *collaborationProjection, rows []collaboration.Entry, v todoPageState, indexKey string) todoFindCache {
	query := v.Query
	if v.Find.Enabled {
		query = strings.TrimSpace(v.Find.Query)
	}
	if query == "" {
		p.todoFindCache = todoFindCache{}
		return p.todoFindCache
	}
	ready := v.Branch == "" || p.collaborationIndex.ready && p.collaborationIndex.key == indexKey
	key := todoFindKey{projection, projection.generation, query, v.Filter, v.Tag, v.Branch, indexKey, v.Find.Enabled, ready}
	if p.todoFindCache.key == key {
		return p.todoFindCache
	}
	result := todoFindCache{key: key, matches: make(map[string]collaborationview.TodoSearchMatch)}
	hitIDs := map[string]bool{}
	if v.Find.Enabled {
		for _, entry := range projection.search.Filter(query, v.Filter, v.Tag) {
			hitIDs[entry.ID] = true
		}
	}
	for i, entry := range rows {
		if v.Find.Enabled && !hitIDs[entry.ID] {
			continue
		}
		if v.Find.Enabled {
			result.hits = append(result.hits, listFindHit{id: entry.ID, row: i})
		}
		result.matches[entry.ID] = todoSearchMatch(entry, query)
	}
	p.todoFindCache = result
	return result
}

func todoSearchMatch(entry collaboration.Entry, query string) collaborationview.TodoSearchMatch {
	if digits, ok := strings.CutPrefix(strings.TrimSpace(query), "#"); ok {
		if n, err := strconv.ParseUint(digits, 10, 64); err == nil && n > 0 && n == entry.PublicNumber {
			return collaborationview.TodoSearchMatch{Number: []viewui.TextRange{{Start: 0, End: len(strconv.FormatUint(n, 10)) + 1}}}
		}
	}
	query = strings.ToLower(query)
	title := todoMatchRanges(entry.Title, query, -1)
	tag := todoMatchRanges(entry.Tag, query, -1)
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
	if setExcerpt(entry.Title, title) || setExcerpt(entry.Body, todoMatchRanges(entry.Body, query, 1)) ||
		setExcerpt(entry.Tag, tag) || setExcerpt(entry.Anchor.OID, todoMatchRanges(entry.Anchor.OID, query, 1)) {
		return match
	}
	combined := entry.Title + " " + entry.Body + " " + entry.Tag + " " + entry.Anchor.OID
	setExcerpt(combined, todoMatchRanges(combined, query, 1))
	return match
}

// The published entry index uses strings.ToLower. Convert its byte offsets
// in one pass, even where the UTF-8 width of a lowercase rune differs.
func todoMatchRanges(text, query string, limit int) []viewui.TextRange {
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

func (a *App) prepareTodoFind(s *session, p *page, view *collaborationView, r collaboration.Request) error {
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
		v := view.todoListValue()
		projection, indexKey := a.todoFindProjection(s, p, v)
		rows, _ := p.todoListRows(projection, v, indexKey)
		hit := listFindStep(p.todoFindResults(projection, rows, v, indexKey).hits, view.Find.Current, r.Target)
		view.Find.Current = hit.id
		view.FindReveal = 0
		if hit.row >= 0 {
			view.FindReveal = a.todoFindSerial + 1
		}
	}
	return nil
}

func (a *App) todoFindProjection(s *session, p *page, v todoPageState) (*collaborationProjection, string) {
	_, projection := a.collaborationViewState(s)
	projection.listEntries()
	if v.Branch != "" {
		return projection, a.collaborationIndexKeyForProjection(s, p, projection)
	}
	return projection, ""
}
