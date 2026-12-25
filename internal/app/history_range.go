package app

import (
	"context"
	"maps"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

// historyRange pairs the query that produced an index with the reference
// names that produced its tips. The installed window keeps those exact OIDs.
// A new traversal can resolve the same names against newer metadata.
type historyRange struct {
	query            gitread.Query
	mode             string
	included, hidden map[string]bool
}

// The result borrows the owner's immutable values until detached for a worker.
// Only a first read or a legacy checkpoint lacks an applied filter.
func (p *page) appliedHistoryRange() historyRange {
	return p.historyRangeFor(p.query, p.appliedFilter)
}

func (p *page) savedHistoryRange(v *savedPage) historyRange {
	// Older workspaces preserved only the page's reference names.
	scope := v.AppliedFilter
	if scope == nil && v.ReferenceMode != "" {
		scope = &filterState{ReferenceMode: v.ReferenceMode, Included: v.Included, Hidden: v.Hidden}
	}
	q := v.Query
	q.Path = savedHistoryPath(*v)
	return p.historyRangeFor(q, scope)
}

func (p *page) historyRangeFor(q gitread.Query, scope *filterState) historyRange {
	r := historyRange{query: q, mode: p.referenceMode, included: p.included, hidden: p.hidden}
	if scope != nil {
		r.mode, r.included, r.hidden = scope.ReferenceMode, scope.Included, scope.Hidden
	}
	if p.kind == pagekind.File {
		r.mode = "fixed"
	}
	return r
}

func (r historyRange) detached() historyRange {
	r.query = cloneUIQuery(r.query)
	r.included, r.hidden = maps.Clone(r.included), maps.Clone(r.hidden)
	return r
}

func (r historyRange) dynamic() bool {
	return r.mode == "all" || r.mode == "selected"
}

// A location may publish fresh metadata only over the original observation.
// The shared navigation token covers references and worktrees.
func (p *page) historyRefsVersion(s *session) string {
	return cmdkernel.Key([]any{s.referencesToken(), p.repo.Head, p.repo.Branch, s.stashes})
}

func (r historyRange) resolve(s *session, repo *gitread.Repo) gitread.Query {
	q := r.query
	if r.dynamic() {
		q.Tips = s.referenceTips(repo, r.mode, r.included, r.hidden)
	}
	return q
}

// Independent queries discard the metadata. A successful location publishes
// it with the index so branch badges and future reads use those same tips.
func (r historyRange) refreshed(ctx context.Context, repo *gitread.Repo) (gitread.Query, *historyread.Repository, error) {
	r.query.Skip = 0
	if !r.dynamic() {
		return r.query, nil, nil
	}
	refs, trees, stashes, err := repo.ReadMetadata(ctx)
	if err != nil {
		return gitread.Query{}, nil, err
	}
	fresh := &historyread.Repository{Location: repo.Location(), Repo: repo, Refs: refs, Worktrees: trees, Stashes: stashes}
	return r.resolve(&session{refs: refs, worktrees: trees}, repo), fresh, nil
}

// Replacing or extending the window must not apply an unsuccessful scope edit.
func (p *page) historyBaseline(s *session) filterState {
	if p.appliedFilter == nil {
		return currentFilter(s, p)
	}
	v := *cloneFilterState(p.appliedFilter)
	if v.ReferenceMode == "" { // Older workspaces kept the mode only on the page.
		v.ReferenceMode = p.referenceMode
	}
	return v
}

func pageReferenceScopeValue(p *page) referenceScopeSummary {
	return referenceScopeValue(p.included, p.hidden, p.referenceMode)
}
