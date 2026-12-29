package app

// Cross-feature coordination. Match persisted open sessions and source readings to the
// restored catalog.

import (
	"xggit/internal/repocatalog"
)

func (a *App) catalogPrepareRestore() {
	if a.catalog.Store() == nil {
		return
	}
	sessions, active := a.sourceReadings.Restore(a.catalog.Store().Snapshot(), a.prefs.OpenSessions, a.prefs.ActiveRepo, func(path string) savedSession { return savedSession{Path: path} })
	a.installOpenReadings(sessions, active)
}

func (a *App) catalogRefForSession(s *session) (repocatalog.Reference, bool) {
	return s.catalogRepository().Reference(a.catalog.Store())
}

func (v savedSession) CatalogEntry() (string, int) { return v.EntryID, len(v.Pages) }
func (v savedSession) WithCatalogSource(ref repocatalog.Reference) savedSession {
	v.EntryID, v.SourceID = ref.EntryID, ref.SourceID
	return v
}
