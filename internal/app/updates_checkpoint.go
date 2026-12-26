// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"xggit/internal/feature/updates"
	"xggit/internal/workspacesnapshot"
)

func captureUpdatesWindow(a *App, v *savedPanels) {
	v.Updates = a.updates.State.Save().Updates
}

func installUpdatesWindow(a *App, v *savedPanels) {
	a.updates.State = a.updates.State.Restored(updates.SavedPanel{Updates: v.Updates})
}

func encodeUpdatesWindow(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.Updates = v.Updates
}

func decodeUpdatesWindow(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.Updates = v.Updates
}
