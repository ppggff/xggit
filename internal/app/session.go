// Cross-feature coordination. Reconcile runtime tabs with startup and catalog readings.
package app

import (
	"xggit/internal/feature/sidebar"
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
	a.prefs.OpenSessions, a.prefs.ActiveRepo = a.captureSessionState()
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
	if a.catalog.Store() != nil {
		catalog := a.catalog.Store().Snapshot()
		for i := range sessions {
			saved := &sessions[i]
			lookup := a.sessions.At(i).repo.Identity()
			if a.sessions.At(i).unavailable.Present() && saved.SourceID != "" {
				lookup = saved.SourceID
			}
			ref, ok := catalog.Resolve(lookup)
			if !ok {
				ref, ok = catalog.Resolve(saved.Path)
			}
			if ok {
				saved.EntryID, saved.SourceID = ref.EntryID, ref.SourceID
			}
		}
	}
	sessions = append(sessions, a.startup.Remaining(sessions)...)
	if s := a.current(); s != nil {
		active = s.repo.Location()
	} else if !a.startup.Pending(active) {
		active = ""
	}
	return sessions, active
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
	if a.closing || a.openJob.Busy {
		return
	}
	if len(a.openQueue) > 0 {
		path := a.openQueue[0]
		a.openQueue = a.openQueue[1:]
		a.readRepositorySnapshot(path)
	} else if a.startup.Active() != "" {
		for _, s := range a.sessions.All() {
			if s.repo.Location() == a.startup.Active() {
				a.selectRepository(s)
				break
			}
		}
		a.forgetStartupFocus()
	}
	if len(a.openQueue) == 0 && !a.openJob.Busy {
		a.resetStartupNavigation()
	}
	a.finishWorkspaceStartup()
}

func pageSnapshot(p *page) savedPage {
	// Do not replace an installed snapshot by an empty reader between
	// repository identity, history and file completions.
	if saved := p.primary.next.saved; saved != nil {
		v := *saved
		checkpoints.waiting.Capture(p, &v)
		return v
	}
	v := capturePage(p)
	checkpoints.ready.Capture(p, &v)
	return v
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
