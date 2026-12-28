package app

// Cross-feature coordination. Transfer the updates window value without starting a check or
// installation.

func captureUpdatesWindow(a *App, v *savedPanels) {
	v.savedUpdates = a.updates.State.Save()
}

func installUpdatesWindow(a *App, v *savedPanels) {
	a.updates.State = a.updates.State.Restored(v.savedUpdates)
}
