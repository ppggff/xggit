package app

// Cross-feature coordination. Record the session and its reading position when a catalog
// entry is used.

import (
	"fmt"
	"time"

	"xggit/internal/repocatalog"
)

func (a *App) catalogUpdate(edit func(*repocatalog.Catalog) error) error {
	if a.catalog.Store() == nil {
		return fmt.Errorf("仓库目录不可用")
	}
	c := a.catalog.Store().Snapshot()
	if err := a.catalog.Store().Update(c.Revision, nil, edit); err != nil {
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
	if a.sourceReadings == nil {
		a.sourceReadings = map[string]savedSession{}
	}
	for _, saved := range a.prefs.OpenSessions {
		if saved.Path == s.repo.Location() && saved.SourceID != "" {
			a.sourceReadings[catalogSessionKey(repocatalog.Reference{EntryID: saved.EntryID, SourceID: saved.SourceID})] = saved
			return
		}
	}
}
func (a *App) catalogReading(ref repocatalog.Reference) (savedSession, bool) {
	if saved, ok := a.sourceReadings[catalogSessionKey(ref)]; ok {
		return saved, true
	}
	c := a.catalog.Store().Snapshot()
	for _, saved := range a.sourceReadings {
		if current, ok := c.Resolve(saved.SourceID); ok && current == ref {
			return saved, true
		}
	}
	return savedSession{}, false
}
func (a *App) touchCatalog(location string) {
	if a.catalog.Store() == nil {
		return
	}
	_ = a.catalogUpdate(func(c *repocatalog.Catalog) error {
		if ref, ok := c.Resolve(location); ok {
			e := c.Entries[ref.EntryID]
			e.LastOpened = time.Now().UnixMilli()
			c.Entries[e.ID] = e
		}
		return nil
	})
}
