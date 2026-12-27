package app

// Cross-feature coordination. Combine history, comparison and repository observations for
// page navigation and labels.

import (
	"xggit/internal/feature/detail"
	"xggit/internal/preferences"

	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

func (a *App) parentShort(id string, parents []string) string {
	return detail.ParentID(id, parents, preferences.HashLength(a.prefs.HashLength))
}

func comparisonLabel(a *App, p *page) string {
	explicit := p.timeline.Selected().Len() == 2 || p.kind.Traits().Comparison && !p.compare.Visiting() || p.kind == pagekind.Stash
	return detail.ComparisonLabel(p.Comparison, p.commit, p.info.Parent(), explicit, a.short)
}

func codeSearchRevision(s *session, source *page) string {
	rev := source.Comparison.New
	if rev == "" {
		rev = source.sourceRev
	}
	if rev == "" {
		if source.repo != nil {
			rev = source.repo.Head
		} else {
			rev = s.repo.Head
		}
	}
	if source.kind == pagekind.Working {
		rev = "WORKTREE"
	}
	return rev
}

// Dynamic references retain names, rather than the OIDs they resolved to during
// the last read. Fixed revisions/exact sets keep their own domain query.
func (p *page) dynamicReferences() bool {
	return p != nil && p.timeline.DynamicReferences(p.kind == pagekind.File)
}

// A manual refresh discovers repository metadata before it starts the list
// job. The same source slot can also serve unrelated file or comment reads.
func (p *page) sourceRefreshing() bool {
	return p.loadingSnapshot || p.sourceJob.Busy && p.sourceJob.Operation == "refresh-repository"
}

func (p *page) historySourcePending() bool { return p.restoreUnfinished() || p.sourceRefreshing() }

func cancelResultOpen(s *session) {
	if s != nil {
		s.stopVersionFilesRead()
		s.stopRecentRead()
		s.reportRecentReadError("")
	}
	if s != nil && s.current() != nil && s.current().kind == pagekind.Search && s.current().fileJob.Busy {
		s.current().stopFileRead()
	}
}

// A single large history can stay parked while a non-history tab is visible.
// Its graph edges are shared with that same live page. Bound the incremental
// row metadata, ancestry lists and badges independently of the graph width.
const parkedHistoryCommits = 80_000

// Called inside the original refresh or location commit. The page owns its
// repository descriptor. Reference and worktree names belong to the session.
func (s *session) installPageMetadata(p *page, fresh historyread.Repository) {
	s.receivePageMetadata(fresh)
	for _, page := range s.pages.All() {
		page.invalidateMembership()
	}
	p.pageState = p.withRepo(fresh.Repo)
}

func hasHistory(p *page) bool {
	return p.kind.Traits().List == pagekind.Commits
}
