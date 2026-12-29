package discussion

import (
	"slices"
	"strings"

	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/listfind"
)

func (cache *RowsCache) Filtered(projection *Projection, v List, branch BranchIndex, indexKey string) ([]collaboration.Entry, string) {
	rows := cache.rows(projection, v.ListQuery(), v.Filter, v.Tag)
	if v.Branch == "" {
		return rows, ""
	}

	if !branch.ready || branch.key != indexKey {
		if branch.err != "" {
			return []collaboration.Entry{}, branch.err + "；请刷新重试"
		}
		return []collaboration.Entry{}, "正在检查分支归属…"
	}
	return slices.DeleteFunc(rows, func(entry collaboration.Entry) bool {
		return entry.Kind != "todo" && !branch.matches[entry.Anchor.OID]
	}), branch.err
}

type findKey struct {
	projection                        *Projection
	generation                        uint64
	query, status, tag, branch, index string
	locate, ready                     bool
}

type FindCache struct {
	key        findKey
	hits       []listfind.Hit
	highlights map[string]collaborationview.TodoSearchMatch
}

func (cache *FindCache) Results(projection *Projection, rows []collaboration.Entry, v List, branch BranchIndex, indexKey string) Matches {
	query := v.Query
	if v.Find.Enabled {
		query = strings.TrimSpace(v.Find.Query)
	}
	if query == "" {
		*cache = FindCache{}
		return cache.matches()
	}
	ready := v.Branch == "" || branch.ready && branch.key == indexKey
	key := findKey{projection, projection.generation, query, v.Filter, v.Tag, v.Branch, indexKey, v.Find.Enabled, ready}
	if cache.key == key {
		return cache.matches()
	}
	result := FindCache{key: key, highlights: make(map[string]collaborationview.TodoSearchMatch)}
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
			result.hits = append(result.hits, listfind.Hit{ID: entry.ID, Row: i})
		}
		result.highlights[entry.ID] = SearchMatch(entry, query)
	}
	*cache = result
	return cache.matches()
}

// Matches retains the current ordered hits privately. The native list
// receives its own ranges. The CLI only needs a count and a row number.
type Matches struct {
	hits       []listfind.Hit
	highlights map[string]collaborationview.TodoSearchMatch
}

func (c *FindCache) matches() Matches             { return Matches{hits: c.hits, highlights: c.highlights} }
func (m Matches) Count(current string) (int, int) { return listfind.Count(m.hits, current) }
func (m Matches) Row(index int) int               { return m.hits[index].Row }
func (m Matches) Step(current, direction string) listfind.Hit {
	return listfind.Step(m.hits, current, direction)
}
func (m Matches) Highlights() map[string]collaborationview.TodoSearchMatch {
	return collaborationview.CloneMatches(m.highlights)
}

// FindIndex avoids Git and catalog access when the list has no branch filter.
func (v List) FindIndex(index func() string) string {
	if v.Branch == "" {
		return ""
	}
	return index()
}

// FindRows shares the filtered row order between stepping and CLI observations.
func (cache *FindCache) FindRows(projection *Projection, rows *RowsCache, v List, branch BranchIndex, indexKey string) ([]collaboration.Entry, Matches) {
	entries, _ := rows.Filtered(projection, v, branch, indexKey)
	return entries, cache.Results(projection, entries, v, branch, indexKey)
}

func (result Matches) ProjectFind(m *collaborationview.Model, v List) {
	m.LocateMode, m.LocateQuery, m.LocateReveal = v.Find.Enabled, v.Find.Query, v.FindReveal
	m.SearchMatches = result.Highlights()
	if v.Find.Enabled {
		m.LocateIndex, m.LocateCount = result.Count(v.Find.Current)
		if m.LocateIndex > 0 {
			m.LocateTarget = v.Find.Current
		}
	}
}

// FindPosition exposes one value in the current filtered order. The
// observer receives neither the row slice nor a pointer to the find cache.
type FindPosition struct {
	Index, Count int
	Current      collaboration.Entry
}

func (cache *FindCache) Position(projection *Projection, rows *RowsCache, v List, branch BranchIndex, indexKey, current string) FindPosition {
	entries, hits := cache.FindRows(projection, rows, v, branch, indexKey)
	i, n := hits.Count(current)
	position := FindPosition{Index: i, Count: n}
	if i > 0 {
		position.Current = entries[hits.Row(i-1)]
	}
	return position
}
