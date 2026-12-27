package app

// Cross-feature coordination. Match persisted open sessions and source readings to the
// restored catalog.

import (
	"sort"

	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

func (a *App) catalogPrepareRestore() {
	if a.catalog.Store() == nil {
		return
	}
	c := a.catalog.Store().Snapshot()
	resolve := func(saved savedSession) (repocatalog.Reference, bool) {
		ref, ok := c.Resolve(saved.SourceID)
		if !ok {
			ref, ok = c.Resolve(saved.Path)
		}
		return ref, ok
	}
	preferred := map[string]savedSession{}
	for _, saved := range a.prefs.OpenSessions {
		if ref, ok := resolve(saved); ok && c.Entries[ref.EntryID].DefaultSourceID == ref.SourceID {
			if prior, exists := preferred[ref.EntryID]; !exists || len(saved.Pages) > len(prior.Pages) {
				preferred[ref.EntryID] = saved
			}
		}
	}
	var sessions []savedSession
	seen := map[string]bool{}
	remember := func(ref repocatalog.Reference, saved savedSession) {
		if a.sourceReadings == nil {
			a.sourceReadings = map[string]savedSession{}
		}
		saved.EntryID, saved.SourceID = ref.EntryID, ref.SourceID
		a.sourceReadings[catalogSessionKey(ref)] = saved
	}
	for _, saved := range a.prefs.OpenSessions {
		ref, ok := resolve(saved)
		if ok {
			entry := c.Entries[ref.EntryID]
			if entry.Archived {
				remember(ref, saved)
				continue
			}
			if ref.SourceID != entry.DefaultSourceID {
				remember(ref, saved)
				selected := repocatalog.Reference{EntryID: entry.ID, SourceID: entry.DefaultSourceID}
				replacement, found := preferred[entry.ID]
				if !found {
					replacement, found = a.catalogReading(selected)
				}
				if !found {
					replacement = savedSession{Path: sourceaccess.Location(c, entry.Sources[entry.DefaultSourceID]), EntryID: selected.EntryID, SourceID: selected.SourceID}
				}
				if a.prefs.ActiveRepo == saved.Path {
					a.redirectActiveSource(replacement.Path)
				}
				saved = replacement
			}
			if seen[entry.ID] {
				continue
			}
			seen[entry.ID] = true
		}
		sessions = append(sessions, saved)
	}
	a.installOpenReadings(sessions, a.prefs.ActiveRepo)
}
func (a *App) savedCatalogSources() []string {
	keys := make([]string, 0, len(a.sourceReadings))
	for key := range a.sourceReadings {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
func (a *App) catalogRefForSession(s *session) (repocatalog.Reference, bool) {
	if a.catalog.Store() == nil {
		return repocatalog.Reference{}, false
	}
	keys := make([]string, 0, 3)
	if s.unavailable.Present() && s.unavailable.Source() != "" {
		keys = append(keys, s.unavailable.Source())
	}
	if s.repo != nil {
		keys = append(keys, s.repo.Identity(), s.repo.Location())
	}
	return a.catalog.Store().ResolveFirst(keys...)
}
