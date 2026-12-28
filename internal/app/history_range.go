package app

// Cross-feature coordination. Supply current repository metadata or a saved filter to the
// immutable traversal.

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

type historyRange struct{ history.Range }

func (r historyRange) resolve(s *session, repo *gitread.Repo) gitread.Query {
	return r.Resolve(repo, s.refs, s.worktrees)
}

// The result shares the immutable publication with the worker.
// Only a first read or a legacy checkpoint lacks an applied filter.
func (p *page) appliedHistoryRange() historyRange {
	return historyRange{p.timeline.AppliedRange(p.Kind() == pagekind.File)}
}

func (p *page) savedHistoryRange(v *savedPage) historyRange {
	// Older workspaces preserved only the page's reference names.
	scope := v.AppliedFilter
	if scope == nil && v.ReferenceMode != "" {
		scope = &filterState{ReferenceMode: v.ReferenceMode, Included: v.Included, Hidden: v.Hidden}
	}
	q := v.Query
	q.Path = history.SavedPath(v.Kind, v.Query.Path, v.historyInputs())
	return p.historyRangeFor(q, scope)
}

func (p *page) historyRangeFor(q gitread.Query, scope *filterState) historyRange {
	return historyRange{p.timeline.RangeFor(q, scope, p.Kind() == pagekind.File)}
}

// A location may publish fresh metadata only over the original observation.
// The shared navigation token covers references and worktrees.
func (p *page) historyRefsVersion(s *session) string {
	return cmdkernel.Key([]any{s.referencesToken(), p.repo.Head, p.repo.Branch, s.stashes})
}

// Replacing or extending the window must not apply an unsuccessful scope edit.
func (p *page) historyBaseline(s *session) filterState {
	if !p.timeline.HasAppliedFilter() {
		return currentFilter(s, p)
	}
	v := *cloneFilterState(p.timeline.AppliedFilter())
	if v.ReferenceMode == "" { // Older workspaces kept the mode only on the page.
		v.ReferenceMode = p.timeline.ReferenceMode()
	}
	return v
}

func pageReferenceScopeValue(p *page) referenceScopeSummary {
	return p.timeline.Scope()
}
