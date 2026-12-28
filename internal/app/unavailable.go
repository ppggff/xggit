package app

// Cross-feature coordination. Bind failed discovery to one retained repository reading.

import (
	"xggit/internal/feature/workspace"
)

// Failed startup opens retain the original session as data, rather than
// replacing its saved pages with an empty view at the next application exit.
func (a *App) addUnavailable(saved savedSession, err error, activate bool) *session {
	a.finishStartupPaths(saved.Path)
	if s, ok := workspace.FirstOffline(saved.Path, a.sessions.All(), func(s *session) (string, bool) {
		if !s.unavailable.Present() {
			return "", false
		}
		return s.repo.Location(), true
	}); ok {
		s.unavailable = s.unavailable.WithReason(err.Error())
		if activate {
			a.selectRepository(s)
		}
		return s
	}
	r := workspace.Placeholder(saved.Path)
	s := placeholderRepository(r)
	s.unavailable = workspace.Unavailable(saved).WithReason(err.Error())
	s.installPlaceholder()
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
			old.stopLocateRead()
			old.stopWorktreeRead()
			for _, p := range old.pages.All() {
				p.stopMetadataRead()
				p.stopHistoryWorkers()
				p.stopReferenceRead()
			}
			old.stopModuleRead()
		}
	}
}
