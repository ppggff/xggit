package app

// Cross-feature coordination. Store the activity window's saved panel state without starting
// its tasks.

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
