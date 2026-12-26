package history

import (
	"math/bits"
	"slices"
	"strings"
	"unicode/utf8"

	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyview"
	"xggit/internal/listfind"
	"xggit/internal/searchterm"
	"xggit/internal/workspacesnapshot"
)

type FindResult struct {
	key     string
	query   string
	hits    []listfind.Hit // local rows and temporary previews only
	matches *Matches
	matcher historyview.FindMatcher
	// One-based block numbers, immutable for the lifetime of this projection.
	blockCount int
	blockByRow []uint8
}

func (v FindResult) Position(current string) (index, count int) {
	if v.matches != nil {
		return v.matches.Position(current)
	}
	return listfind.Count(v.hits, current)
}

func (v FindResult) Query() string          { return v.query }
func (v FindResult) Count() int             { return len(v.hits) }
func (v FindResult) Capacity() int          { return cap(v.hits) }
func (v FindResult) Hit(i int) listfind.Hit { return v.hits[i] }
func (v FindResult) Hits() []listfind.Hit   { return slices.Clone(v.hits) }
func (v FindResult) BlockRows() []uint8     { return slices.Clone(v.blockByRow) }
func (v FindResult) SharesHits(other FindResult) bool {
	return len(v.hits) > 0 && len(v.hits) == len(other.hits) && &v.hits[0] == &other.hits[0]
}
func (v FindResult) SharesBlocks(other FindResult) bool {
	return len(v.blockByRow) > 0 && len(v.blockByRow) == len(other.blockByRow) && &v.blockByRow[0] == &other.blockByRow[0]
}
func (v FindResult) Matcher() historyview.FindMatcher { return v.matcher }
func (v FindResult) Step(current, direction string) listfind.Hit {
	return listfind.Step(v.hits, current, direction)
}
func (v FindResult) Filtered(rows Table) Table {
	result := make([]gitread.Commit, 0, len(v.hits))
	for _, hit := range v.hits {
		result = append(result, rows.Commit(hit.Row))
	}
	return ComparisonTable(graph.Build(result, nil))
}

// A complete Git result takes precedence over a provisional literal match.
// A partially edited expression is highlighted only by its effective terms.
func ResolvedResult(find workspacesnapshot.AppListFind, key, query string, matches *Matches) (FindResult, bool) {
	if matches != nil {
		return FindResult{key: key, query: query, matches: matches}, true
	}
	if searchterm.IsExpression(find.Kind, find.Query, find.Regexp) || find.Pinned != "" || find.Regexp || find.Kind != "" && find.Kind != "commit" {
		return FindResult{query: query}, true
	}
	return FindResult{}, false
}

// Search returns a new cache value. A previous result can still be in use
// by a detached document when a query narrows or another block arrives.
func (v FindResult) Search(rows Table, key string, find workspacesnapshot.AppListFind, local bool, blocks Messages) FindResult {
	query := strings.TrimSpace(find.Query)
	if !find.Enabled && !local || query == "" {
		return FindResult{}
	}
	if v.key != key || v.blockCount != blocks.Len() {
		v = FindResult{}
	}
	if v.query == query {
		return v
	}
	next := FindResult{key: key, query: query, matcher: historyview.NewFindMatcher(query), blockCount: blocks.Len(), blockByRow: v.blockByRow}
	if next.blockByRow == nil && !local && next.blockCount > 1 && next.blockCount <= 255 {
		next.blockByRow = blocks.Index(rows.Len(), rows.layout.RowIndex())
	}
	next.hits = v.localHits(rows, next, blocks)
	return next
}
func (last FindResult) localHits(rows Table, cache FindResult, blocks Messages) []listfind.Hit {
	// Appending to a literal query cannot introduce a new hit in the same
	// document. A replacement, deletion or new document needs a fresh scan.

	narrow := last.query != "" && utf8.ValidString(last.query) && strings.HasPrefix(cache.query, last.query)

	candidates := rows.Len()
	if narrow {
		candidates = len(last.hits)
	}
	// One bit per candidate lets us size the result exactly. Do not grow or
	// rewrite a hit list that an earlier page snapshot may still be reading.
	var matched []uint64
	count := 0
	for i := range candidates {
		row := i
		if narrow {
			row = last.hits[i].Row
		}
		metadata := rows.Metadata(row)
		co := &metadata
		if co.SummaryOnly && cache.blockByRow != nil {
			if block := cache.blockByRow[row]; block != 0 {
				full := blocks.Metadata(int(block)-1, co.OID)
				co = &full
			}
		} else if co.SummaryOnly && cache.blockCount != 0 {
			full := blocks.Full(*co)
			co = &full
		}
		if cache.matcher.Matches(co.Message, co.Author, co.Identity().Committer, co.OID) {
			if matched == nil {
				matched = make([]uint64, (candidates+63)/64)
			}
			matched[i/64] |= 1 << (i % 64)
			count++
		}
	}
	if count == 0 {
		return nil
	}
	if count == candidates && count == len(last.hits) {
		return last.hits
	}
	hits := make([]listfind.Hit, 0, count)
	for block, word := range matched {
		for ; word != 0; word &= word - 1 {
			i := block*64 + bits.TrailingZeros64(word)
			if narrow {
				hits = append(hits, last.hits[i])
			} else {
				hits = append(hits, listfind.Hit{ID: rows.ID(i), Row: i})
			}
		}
	}
	return hits
}
