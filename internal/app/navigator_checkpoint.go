package app

// Cross-feature coordination. Connect saved navigation entries and the panel to the restored
// session and its pages.

import (
	"slices"
	"xggit/internal/feature/navigator"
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

func captureSessionVisits(s *session, v *savedSession) {
	v.Trail = captureTrail(s)
}

func installSessionVisits(s *session, v *savedSession) {
	restoreTrail(s, v.Trail)
}

func encodeSessionVisits(v *savedSession, out *workspacesnapshot.AppSavedSession) {
	out.Trail = v.Trail.Wire(checkpoints.page.EncodeRows(v.Trail.Visits))
}

func decodeSessionVisits(v *workspacesnapshot.AppSavedSession, out *savedSession) {
	out.Trail = navigator.ReadTrail(v.Trail, checkpoints.page.DecodeRows(v.Trail.Visits))
	shareDecodedTips(&out.Trail)
}

func installNavigatorContext(a *App, _ *savedPanels) { a.restoreNavigatorContext() }

func (a *App) restoreNavigatorContext() {
	if a.resume.takeNavigator(a.navigator.Open(), a.navigator.InputSession(), a.openJob.Busy || len(a.openQueue) > 0) {
		a.navigator = a.navigator.Rebound(a.current())
	}
}

func captureTrail(s *session) savedTrail {
	return navigator.CaptureTrail[*page](s.navigation.At, s.navigation.Len(), s.navigation.Index(),
		func(v visit) *savedPage { return v.Saved },
		func(v visit, stop navigator.Stop[*page]) savedPage {
			saved := pageSnapshot(stop.Page)
			saved.Query, saved.Inputs, saved.Commit = stop.Query, nil, stop.Commit
			saveTarget(&saved, stop.Target)
			saved.Parent, saved.Selected = v.Parent, slices.Clone(v.Selected)
			if saved.Reading != nil {
				reading := *saved.Reading
				reading.HistoryCursor = navigator.VisitCursor(v.Cursor, stop.Commit)
				saved.Reading = &reading
			}
			return saved
		})
}
func restoreTrail(s *session, v savedTrail) {
	s.navigation = navigation{}
	s.navigation = navigator.RebindTrail(v, s.pages.Snapshot(), s.workPages,
		func(p *page) string { return p.ID() }, func(v savedPage) string { return v.PageID },
		func(p *page, saved savedPage) visit {
			return (visit{Page: p, NeedsRestore: true}).Captured(saved, visitReading(&saved))
		})
}
