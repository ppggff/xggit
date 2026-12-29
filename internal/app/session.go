package app

// Cross-feature coordination. Reconcile runtime tabs with startup and catalog readings.

import (
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/sidebar"
	"xggit/internal/feature/workspace"
	"xggit/internal/stdwidgets"
)

// Saved sessions intentionally contain query inputs, not cached Git objects.
// Reopening always re-reads repository state through the read-only service.
type savedSession struct {
	EntryID, SourceID                   string `json:",omitempty"`
	SideCursorKey                       string
	SidePosition                        stdwidgets.ListPosition
	FilterCollapsed                     map[string]bool
	Temporary                           string
	Trail                               savedTrail
	Undo, Redo                          []savedUndo
	GroupSort                           map[string]sidebar.Order
	Collapsed                           map[string]bool
	Pages                               []savedPage
	WorkPages                           []savedPage
	Active                              int
	RefsOnly                            bool `json:",omitempty"` // legacy migration
	SideMode                            string
	Path                                string
	Included, Hidden                    map[string]bool
	Text, Kind, QueryPath, Since, Until string
	SideFilter, SideSort                string
	Folds                               map[string]bool
}

func (a *App) captureSessions() {
	a.installOpenReadings(a.captureSessionState())
}

// Capture the current owner-thread reading, without changing prefs mirrors or
// running a user action. A lifecycle retaining it uses cloneCatalogReading to
// detach all nested reading values before installing a different owner.
func captureSessionReading(s *session) savedSession {
	if s.unavailable.Present() {
		return s.unavailable.Snapshot()
	}
	var out savedSession
	checkpoints.session.Capture(s, &out)
	return out
}

func (a *App) captureSessionState() ([]savedSession, string) {
	var sessions []savedSession
	active := a.prefs.ActiveRepo
	for _, s := range a.sessions.All() {
		a.captureSidebarComponentReading(s)
		sessions = append(sessions, captureSessionReading(s))
	}
	if store := a.catalog.Store(); store != nil {
		snapshot := store.Snapshot()
		for i := range sessions {
			saved, s := &sessions[i], a.sessions.At(i)
			saved.EntryID, saved.SourceID = catalog.ReadingIdentity(snapshot, s.repo.Identity(), saved.Path, s.unavailable.Present(), saved.EntryID, saved.SourceID)
		}
	}
	var front *string
	if s := a.current(); s != nil {
		location := s.repo.Location()
		front = &location
	}
	return a.startup.Captured(sessions, active, front)
}
func (a *App) restoreSession(s *session, snapshots ...savedSession) {
	defer a.initializeSessionReadingOptions(s)
	if len(snapshots) == 0 {
		snapshots = a.startup.ForPath(s.repo.Location())
	}
	for _, saved := range snapshots {
		if !a.catalogReadingMatches(saved, s) {
			continue
		}
		checkpoints.session.Install(s, &saved)
		break
	}
}
func (a *App) nextOpen() {
	step, rest, ok := a.startup.Next(a.openQueue, a.closing, a.openJob.Busy)
	if !ok {
		return
	}
	if step.Read {
		a.openQueue = rest
		a.readRepositorySnapshot(step.Path)
	} else if s, ok := workspace.FocusTarget(step, a.sessions.All(), func(s *session) string { return s.repo.Location() }); ok {
		a.selectRepository(s)
	}
	a.startup = a.startup.AfterOpen(step, len(a.openQueue), a.openJob.Busy)
	a.finishWorkspaceStartup()
}

func pageSnapshot(p *page) savedPage {
	return checkpoints.phases.Snapshot(p, p.primary.Next().saved, capturePage)
}

func (a *App) sessionForPage(p *page) *session {
	for _, s := range a.sessions.All() {
		for _, candidate := range s.pages.All() {
			if candidate == p {
				return s
			}
		}
	}
	return nil
}
