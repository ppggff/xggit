package app

// Cross-feature coordination. Install accepted settings and repository reading preferences on
// the application thread.

import (
	"maps"
	"xggit/internal/bookmark"
	"xggit/internal/feature/browse"
	"xggit/internal/feature/search"
)

// A feature that prepared a complete candidate may install it after the
// write. A deferred change to one list or option must preserve independent
// preferences updated in the meantime.
func (a *App) installPreferences(next prefs)                             { a.prefs = next }
func (a *App) installBrowserVisits(visits []browse.Visit)                { a.prefs.RepositoryBrowserHistory = visits }
func (a *App) installFavoriteLists(lists map[string][]bookmark.Bookmark) { a.prefs.Stars = lists }
func (a *App) installSearchLists(lists map[string][]search.Record)       { a.prefs.Searches = lists }
func (a *App) installGraphSpacing(spacing int)                           { a.prefs.GraphLaneSpacing = spacing }
func (a *App) installSidebarVisibility(hidden bool)                      { a.prefs.SidebarHidden = hidden }

func (a *App) keepSearchRecords(key string, records []search.Record) {
	lists := maps.Clone(a.prefs.Searches)
	if lists == nil {
		lists = map[string][]search.Record{}
	}
	lists[key] = records
	a.prefs.Searches = lists
}
func (a *App) installNavigatorVisit(b navVisit) {
	a.prefs.NavigatorRecent = a.prefs.NavigatorRecent.Remember(b)
	a.save()
}

// Open sessions remain an in-memory mirror for migration. Only the workspace
// writes them once it has a durable checkpoint.
func (a *App) installOpenReadings(sessions []savedSession, active string) {
	a.prefs.OpenSessions, a.prefs.ActiveRepo = sessions, active
}
func (a *App) redirectActiveSource(path string) { a.prefs.ActiveRepo = path }
