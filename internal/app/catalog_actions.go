package app

// Cross-feature coordination. Record the session and its reading position when a catalog
// entry is used.

import (
	"time"

	"xggit/internal/feature/catalog"
	"xggit/internal/repocatalog"
)

func (a *App) catalogUpdate(edit func(*repocatalog.Catalog) error) error {
	if err := catalog.Update(a.catalog.Store(), edit); err != nil {
		return err
	}
	a.syncCatalogNames()
	return nil
}
func (a *App) rememberCatalogSession(s *session) {
	if a.catalog.Store() == nil {
		return
	}
	a.captureSessions()
	a.sourceReadings.Remember(a.prefs.OpenSessions, s.repo.Location())
}
func (a *App) catalogReading(ref repocatalog.Reference) (savedSession, bool) {
	return a.sourceReadings.Find(ref, a.catalog.Store().Snapshot)
}
func (a *App) touchCatalog(location string) {
	if a.catalog.Store() != nil {
		_ = a.catalogUpdate(catalog.Touch(location, time.Now))
	}
}
