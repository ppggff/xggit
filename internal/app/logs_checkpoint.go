package app

// Cross-feature coordination. Restore the saved console view separately from the current
// diagnostic stream.

func captureLogWindow(a *App, v *savedPanels) {
	v.Saved = a.logs.Save()
}

func installLogWindow(a *App, v *savedPanels) {
	a.logs.Restore(v.Saved)
	if v.Diagnostics {
		a.logs.Resume(a.logsHost())
	}
}
