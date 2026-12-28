package app

import (
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/searchread"
)

// showMatches gives a page the results of a search without running it. The
// first match is selected.
func showMatches(p *page, query search.Query, hits ...gitread.Match) {
	p.search = p.search.WithResults(search.Target{Query: query}, foundMatches(query, hits...))
}

func foundMatches(query search.Query, hits ...gitread.Match) search.Results {
	return search.ResultsOf(query, searchread.Result{Hits: hits, Index: searchread.Index(hits)})
}

func selectRows(p *page, row int, rows ...int) { p.search = p.search.WithSelection(row, rows) }

// showNearby gives a page the file around the match under its cursor.
func showNearby(p *page, lines ...string) {
	if v, ok := p.search.Unread(p.SourceRevision()); ok {
		p.search = p.search.Asking(v).WithNearby(v, lines)
	}
}
