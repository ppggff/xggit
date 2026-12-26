// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"xggit/internal/workspacesnapshot"
)

func captureActivityWindow(a *App, v *savedPanels) {
	v.SavedPanel = a.activity.State.Save()
}

func installActivityWindow(a *App, v *savedPanels) {
	a.activity.State = a.activity.State.Restored(v.SavedPanel)
}

func encodeActivityWindow(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.Activity = v.Activity
}

func decodeActivityWindow(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.Activity = v.Activity
}
