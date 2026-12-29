package app

// Cross-feature coordination. Supply current repository metadata or a saved filter to the
// immutable traversal.

import (
	"xggit/internal/feature/history"
	"xggit/internal/pagekind"
)

func (p *page) savedHistoryRange(v *savedPage) history.Range {
	return p.timeline.SavedRange(v.Kind, v.Query, v.historyInputs(), v.AppliedFilter, v.ReferenceMode, v.Included, v.Hidden, p.Kind() == pagekind.File)
}

// A location may publish fresh metadata only over the original observation.
// The shared navigation token covers references and worktrees.
func (p *page) historyRefsVersion(s *session) string {
	return history.ReferenceVersion(s.referenceLookup().Token(), p.repo.Head, p.repo.Branch, s.stashes)
}

// Replacing or extending the window must not apply an unsuccessful scope edit.
func (p *page) historyBaseline(s *session) filterState {
	return p.timeline.Baseline(p.filterOwner())
}
