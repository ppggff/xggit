package app

// Cross-feature coordination. Record panel state independently of the persisted operation
// history.

func captureOperationsWindow(a *App, v *savedPanels) {
	v.SavedHistory = a.operations.Save(a.operationsHost())
}

func installOperationsWindow(a *App, v *savedPanels) {
	a.operations.Restore(a.operationsHost(), v.SavedHistory)
}
