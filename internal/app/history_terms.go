package app

// Cross-feature coordination. Adapt shared search commands and cache the editor’s current
// condition projection.

import (
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
	"xggit/internal/workspacesnapshot"
)

// The scheduler, table and status queries borrow the same immutable terms.
// Editing commands still use searchterm.Of to obtain their own writable slices.
type historyLocateConditions struct {
	input    workspacesnapshot.AppListFind
	terms    []gitread.HistoryTerm
	key      string
	draftErr error
}

func (p *page) resolveLocate(find workspacesnapshot.AppListFind) *historyLocateConditions {
	find.Current = "" // Moving within the results does not edit the query.
	if cached := p.locateConditions; cached != nil && cached.input == find {
		return cached
	}
	terms, err := searchterm.Resolve(find)
	p.locateConditions = &historyLocateConditions{input: find, terms: terms, key: gitread.EncodeTerms(terms), draftErr: err}
	return p.locateConditions
}
