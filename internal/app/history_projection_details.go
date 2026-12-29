package app

// Native mount. Bind page details and repository badges to the current history frame.

import (
	"xggit/internal/feature/history"
	"xggit/internal/feature/sidebar"
	"xggit/internal/historyview"
	"xggit/internal/navigationview"
	"xggit/internal/refname"
)

func (a *App) historyDetails(f *historyFrame, v *historyview.Values, controls history.Controls) {
	s, p := f.owner, f.page
	var refs *sidebar.ReferenceCache
	controls.Conditions(v, p.timeline, p.Kind(), p.searchPanel.Filter(), func(target string) []navigationview.MenuItem {
		// References are the page scope, shown by the sidebar, not a condition.
		if refs == nil {
			refs = s.referenceLookup()
		}
		kind := "commit"
		if ref, ok := refs.Lookup(target); ok {
			kind = ref.Kind
		}

		return a.navigationReferenceMenu(f.plan, sideRow{Kind: kind, Target: target, Label: refname.Label(target)})
	})
	records := a.prefs.Searches[p.repo.Identity()]
	recent := make([]history.RecentSearch, len(records))
	for i, r := range records {
		recent[i] = history.RecentSearch{ID: r.ID, Kind: r.Query.Kind, Label: r.Query.SearchLabel(), Starred: r.Starred, Detail: r.Where(f.tr)}
	}
	controls.Records(v, recent, p.searchPanel.Filter())
}
