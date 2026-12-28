package app

// Cross-feature coordination. Convert saved Git and SSH window values without running a
// connection check.

func captureConnectionWindow(a *App, v *savedPanels) {
	v.SavedWindow = a.connections.State.Save()
}

func installConnectionWindow(a *App, v *savedPanels) {
	a.connections.Restore(v.SavedWindow)
}
