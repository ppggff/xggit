package app

// Cross-feature coordination. Connect saved navigation entries and the panel to the restored
// session and its pages.

import (
	"slices"
	"xggit/internal/feature/navigator"
	"xggit/internal/gitread"
	"xggit/internal/workspacesnapshot"
)

func captureNavigatorWindow(a *App, v *savedPanels) {
	v.savedNavigator = a.navigator.Save()
}

func installNavigatorWindow(a *App, v *savedPanels) {
	a.navigator = a.navigator.Restored(v.savedNavigator, a.current())
	if v.Palette {
		a.resume.awaitNavigator(a.navigator.InputSession())
	}
}

func encodeNavigatorWindow(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.NavigatorQuery = v.NavigatorQuery
	out.NavigatorCategory = v.NavigatorCategory
	out.NavigatorSelection = v.NavigatorSelection
	out.Palette = v.Palette
}

func decodeNavigatorWindow(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.NavigatorQuery = v.NavigatorQuery
	out.NavigatorCategory = v.NavigatorCategory
	out.NavigatorSelection = v.NavigatorSelection
	out.Palette = v.Palette
}

func captureSessionVisits(s *session, v *savedSession) {
	v.Trail = captureTrail(s)
}

func installSessionVisits(s *session, v *savedSession) {
	restoreTrail(s, v.Trail)
}

func encodeSessionVisits(v *savedSession, out *workspacesnapshot.AppSavedSession) {
	out.Trail = encodeAppSavedTrail(v.Trail)
}

func decodeSessionVisits(v *workspacesnapshot.AppSavedSession, out *savedSession) {
	out.Trail = decodeAppSavedTrail(v.Trail)
}

func installNavigatorContext(a *App, _ *savedPanels) { a.restoreNavigatorContext() }

func (a *App) restoreNavigatorContext() {
	if a.resume.takeNavigator(a.navigator.Open(), a.navigator.InputSession(), a.openJob.Busy || len(a.openQueue) > 0) {
		a.navigator = a.navigator.Rebound(a.current())
	}
}

func captureTrail(s *session) savedTrail {
	out := savedTrail{Index: s.navigation.Index()}
	if count := s.navigation.Len(); count > 0 {
		out.Visits = make([]savedPage, 0, count)
	}
	for _, v := range s.navigation.All() {
		var saved savedPage
		if v.saved != nil {
			saved = *v.saved
		} else {
			saved = pageSnapshot(v.page)
			saved.Query = v.query
			saved.Inputs = nil
			saved.Commit = v.commit.OID
			saveTarget(&saved, v.ReadingTarget)
			saved.Parent = v.parent
			saved.Selected = slices.Clone(v.selected)
			saved.Query.Skip = v.start
			if saved.Reading != nil {
				reading := *saved.Reading
				reading.HistoryCursor = v.cursor
				if reading.HistoryCursor == "" {
					reading.HistoryCursor = v.commit.OID
				}
				saved.Reading = &reading
			}
		}
		out.Visits = append(out.Visits, saved)
	}
	return out
}
func restoreTrail(s *session, v savedTrail) {
	s.navigation = navigation{}
	pages := s.pages.Snapshot()
	for _, p := range s.workPages {
		if !slices.Contains(pages, p) {
			pages = append(pages, p)
		}
	}
	s.navigation = navigator.RestoreTrail[*page](v.Visits, v.Index, func(saved savedPage) (visit, bool) {
		for _, p := range pages {
			if saved.PageID == p.id {
				copy := saved
				cursor := saved.Commit
				if saved.Reading != nil && saved.Reading.HistoryCursor != "" {
					cursor = saved.Reading.HistoryCursor
				}
				return visit{page: p, needsRestore: true, query: saved.Query, start: saved.Query.Skip, commit: gitread.Commit{OID: saved.Commit}, ReadingTarget: saved.target(), parent: saved.Parent, selected: slices.Clone(saved.Selected), cursor: cursor, saved: &copy}, true
			}
		}
		return visit{}, false
	})
}
