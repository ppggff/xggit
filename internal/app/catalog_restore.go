package app

// Cross-feature coordination. Match saved source identities and drop readings for retired
// catalog entries.

import (
	"xggit/internal/feature/catalog"
	"xggit/internal/gitread"
)

func (a *App) forgetClosedCatalogReading(location string) {
	a.sourceReadings.Forget(a.catalog.Store(), location)
}
func (a *App) recordCatalogSSH(r *gitread.Repo) error {
	return a.catalogUpdate(catalog.RecordSSH(r))
}

// Compatibility commands accept original Git identity and stable catalog IDs.
func (a *App) catalogSessionMatches(s *session, key string) bool {
	return s.catalogRepository().Matches(a.catalog.Store(), key)
}

func (a *App) catalogReadingMatches(saved savedSession, s *session) bool {
	return catalog.ReadingMatches(a.catalog.Store(), s.repo, saved.Path, saved.SourceID)
}
