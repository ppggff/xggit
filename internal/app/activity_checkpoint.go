package app

// Cross-feature coordination. Store the activity window's saved panel state without starting
// its tasks.

func captureActivityWindow(a *App, v *savedPanels) {
	v.SavedPanel = a.activity.State.Save()
}

func installActivityWindow(a *App, v *savedPanels) {
	a.activity.State = a.activity.State.Restored(v.SavedPanel)
}
