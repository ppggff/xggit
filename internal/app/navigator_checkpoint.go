// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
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
