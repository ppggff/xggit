package app

// Cross-feature coordination. Adapt shared search commands and cache the
// editor’s current condition projection.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
	"xggit/internal/workspacesnapshot"
)

// Shared by the history and comparison input surfaces.
func historyEdit(args cmdexec.Args) history.Plan {
	return history.Plan{Mode: args.Mode, Target: args.Target, Scope: args.Scope, Join: args.Join, Kind: args.Kind, Query: args.Query, Regexp: args.Regexp, Direction: args.Direction, Path: args.Path, Since: args.Since, Until: args.Until}
}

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
