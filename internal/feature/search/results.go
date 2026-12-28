package search

import (
	"context"
	"maps"
	"slices"
	"xggit/internal/pagekind"

	"xggit/internal/gitread"
	"xggit/internal/pathlabel"
	"xggit/internal/searchread"
	"xggit/internal/searchview"
)

// Query is a search of the text of one version.
type Query struct {
	Text   string
	Regexp bool
}

// Results is what a search has found. It never changes. The zero value is that
// of a page that has not searched.
type Results struct {
	query    Query
	hits     []gitread.Match
	index    map[string]map[int]gitread.Match // by path and line
	document searchview.Document
}

// ResultsOf prepares what was found for display, which takes long enough to
// belong to the read.
func ResultsOf(query Query, found searchread.Result) Results {
	found.Hits = detachedMatches(found.Hits)
	found.Index = maps.Clone(found.Index)
	for path, lines := range found.Index {
		copy := maps.Clone(lines)
		for line, hit := range copy {
			copy[line] = detachedMatch(hit)
		}
		found.Index[path] = copy
	}
	return ownResults(query, found)
}

// ownResults consumes the fresh result of the background read. Its arrays
// already belong to this request. Do not copy them for each frame.
func ownResults(query Query, found searchread.Result) Results {
	paths := make([]string, 0, len(found.Index))
	for path := range found.Index {
		paths = append(paths, path)
	}
	hints := pathlabel.Hints(paths)
	rows := make([]searchview.Row, len(found.Hits))
	for i, hit := range found.Hits {
		rows[i] = searchview.Row{Hint: hints[hit.Path], Path: hit.Path, Line: hit.Line, Text: hit.Text, Ranges: marks(hit)}
	}
	return Results{query: query, hits: found.Hits, index: found.Index, document: searchview.NewDocument(searchview.DocumentValues{}, rows)}
}

// Read runs a search. A subset keeps only the lines it names.
func Read(ctx context.Context, repo *gitread.Repo, revision string, query Query, subset []searchread.Target) (Results, error) {
	found, err := searchread.Read(ctx, repo, searchread.Query{Revision: revision, Text: query.Text, Regexp: query.Regexp, Subset: subset})
	if err != nil {
		return Results{}, err
	}
	return ownResults(query, found), nil
}

func (r Results) Query() Query { return r.query }

func (r Results) Len() int                 { return len(r.hits) }
func (r Results) Matches() []gitread.Match { return detachedMatches(r.hits) }

func detachedMatch(hit gitread.Match) gitread.Match {
	hit.Ranges = slices.Clone(hit.Ranges)
	return hit
}

func detachedMatches(hits []gitread.Match) []gitread.Match {
	out := slices.Clone(hits)
	for i := range out {
		out[i] = detachedMatch(out[i])
	}
	return out
}

// rowsOf finds the lines among the results and leaves out those that are gone.
func (r Results) rowsOf(wanted []searchread.Target) []int {
	left := make(map[searchread.Target]bool, len(wanted))
	for _, v := range wanted {
		left[v] = true
	}
	var rows []int
	for i, hit := range r.hits {
		if len(left) == 0 {
			break
		}
		if at := targetOf(hit); left[at] {
			rows = append(rows, i)
			delete(left, at)
		}
	}
	return rows
}

func targetOf(hit gitread.Match) searchread.Target {
	return searchread.Target{Path: hit.Path, Line: hit.Line}
}

func marks(hit gitread.Match) []searchview.TextRange {
	var out []searchview.TextRange
	for _, r := range hit.Ranges {
		out = append(out, searchview.TextRange{Start: r.Start, End: r.End})
	}
	return out
}

type AppliedQuery struct {
	Text     string `json:"text"`
	Regexp   bool   `json:"regexp"`
	Revision string `json:"revision"`
}

func (s State) AppliedQuery(kind pagekind.Kind, revision string) *AppliedQuery {
	if kind != pagekind.Search || !s.Shown() {
		return nil
	}
	q := s.Query()
	return &AppliedQuery{Text: q.Text, Regexp: q.Regexp, Revision: revision}
}
