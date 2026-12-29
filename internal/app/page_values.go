package app

// Cross-feature coordination. Combine history, comparison and repository observations for
// page navigation and labels.

import (
	"xggit/internal/feature/detail"
	"xggit/internal/feature/tasks"

	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

func comparisonLabel(a *App, p *page) string {
	return (detail.PageLabel{Kind: p.Kind(), Selected: p.timeline.Selected().Len(), Visiting: p.compare.Visiting(), CommitID: p.CommitID(), Parents: p.ParentCount(), Parent: p.info.Parent()}).Text(p.Comparison(), a.short)
}

func codeSearchRevision(s *session, source *page) string {
	return source.SearchRevision(func() string {
		if source.repo != nil {
			return source.repo.Head
		}
		return s.repo.Head
	})
}

// Dynamic references retain names, rather than the OIDs they resolved to during
// the last read. Fixed revisions/exact sets keep their own domain query.
func (p *page) dynamicReferences() bool {
	return p != nil && p.timeline.PageReferences(p.Kind())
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
	if s != nil && s.current() != nil && tasks.CancelSearchFile(s.current().Kind(), s.current().fileJob.Busy) {
		s.current().stopFileRead()
	}
}

// Called inside the original refresh or location commit. The page owns its
// repository descriptor. Reference and worktree names belong to the session.
func (s *session) installPageMetadata(p *page, fresh historyread.Repository) {
	s.receivePageMetadata(fresh)
	for _, page := range s.pages.All() {
		page.invalidateMembership()
	}
	p.bindPageRepository(fresh.Repo)
}

func hasHistory(p *page) bool {
	return p.Kind().Traits().List == pagekind.Commits
}

// Both a main-history jump and rebuilding a recent page supersede the
// same navigation reads. Keep their cancellation order on the owning thread.
func (a *App) supersedeNavigation(s *session) {
	cancelResultOpen(s)
	a.stopRepositoryOpen()
	s.stopLocateRead()
	s.stopWorktreeRead()
}
