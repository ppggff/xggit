// Cross-feature coordination. Bind failed discovery to one retained repository reading.
package app

import (
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/workspacenav"
)

// Failed startup opens retain the original session as data, rather than
// replacing its saved pages with an empty view at the next application exit.
func (a *App) addUnavailable(saved savedSession, err error, activate bool) *session {
	a.finishStartupPaths(saved.Path)
	for _, s := range a.sessions.All() {
		if s.unavailable.Present() && s.repo.Location() == saved.Path {
			s.unavailable = s.unavailable.WithReason(err.Error())
			if activate {
				a.selectRepository(s)
			}
			return s
		}
	}
	r := gitread.Placeholder(saved.Path)
	r.Bare = true
	s := &session{commandEpoch: historyCommandIdentity.Add(1), repo: r, unavailable: savedPlaceholder(saved).WithReason(err.Error()), pages: workspacenav.Of(newPage(r, "历史", pagekind.History))}
	a.installSessionState(s, saved.Path, false, activate)
	return s
}

// Replacing a recovered placeholder is performed before Common de-duplication.
// Keep already-open pages and cached worktrees when the same repository was
// opened through another worktree while its saved path was unavailable.
func (a *App) installSession(s *session, path string, restoring bool) {
	a.retireMergedSessionJobs(s, restoring)
	a.installSessionState(s, path, restoring, true)
}

func (a *App) retireMergedSessionJobs(s *session, restoring bool) {
	if !restoring {
		return
	}
	for _, old := range a.sessions.All() {
		if old != s && !old.unavailable.Present() && old.repo.Identity() == s.repo.Identity() {
			old.releaseBranchWindows()
			old.locateJob.Stop()
			old.workJob.Stop()
			for _, p := range old.pages.All() {
				p.metadataJob.Stop()
				p.stopHistoryWorkers()
				p.referenceJob.Stop()
			}
			old.moduleJob.Stop()
		}
	}
}
