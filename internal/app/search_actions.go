package app

import (
	"slices"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
)

// Availability asks only whether a loaded result exists; it must not build a
// copy of every selected commit or match while describing the command catalog.
func hasSelectedMatch(p *page) bool {
	if p.matchSelected.Len() == 0 {
		return false
	}
	for i := range p.matches {
		if p.matchSelected.Has(i) {
			return true
		}
	}
	return false
}

func selectedMatches(p *page) []gitread.Match {
	var out []gitread.Match
	for i, m := range p.matches {
		if p.matchSelected.Has(i) {
			out = append(out, m)
		}
	}

	return out
}

func (a *App) selectedSearchTab(s *session, p *page) {

	hits := selectedMatches(p)
	if len(hits) == 0 {
		return
	}
	q := newPage(p.repo, "", pagekind.Search)
	q.pageState = q.withRevision(p.sourceRev)
	q.draft = q.draft.WithText(p.searchReading.text).WithRegexp(p.searchReading.regexp)
	for i, m := range hits {
		hits[i].Ranges = slices.Clone(m.Ranges)
		q.searchSubset = append(q.searchSubset, searchread.Target{Path: m.Path, Line: m.Line})
	}
	q.resetSearchResults(hits, searchread.Index(hits), p.searchReading.text, p.searchReading.regexp)
	q.matchRow = 0
	q.matchSelected.Add(0)
	if !a.addPage(s, q) {
		return
	}
	a.searchContext(q)
}
