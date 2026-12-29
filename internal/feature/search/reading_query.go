package search

import (
	"xggit/internal/pagekind"
)

// ReadingQuery describes the displayed results before considering a queued
// replacement, the saved page, or the previous failed code search.
func (s State) ReadingQuery(restored func() (Query, bool), failed func() (string, Query)) (Query, bool) {
	if s.Shown() {
		return s.Query(), true
	}
	if next, ok := s.Waiting(); ok {
		return next.Query, true
	}
	if saved, ok := restored(); ok {
		return saved, true
	}
	kind, query := failed()
	if kind == "code" {
		return query, true
	}
	return Query{}, false
}

func (v SavedQuery) SavedReadingQuery(kind pagekind.Kind, hasInputs bool, text, query string) (Query, bool) {
	if !v.ShouldRestore(hasInputs) {
		return Query{}, false
	}
	v = v.WithLegacySearch(kind, hasInputs, text, query)
	return Query{Text: v.AppliedSearch, Regexp: v.AppliedSearchRegexp}, true
}
