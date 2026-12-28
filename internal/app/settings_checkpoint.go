package app

// Cross-feature coordination. Install the saved settings panel without applying the editor's
// draft.

func captureSettingsWindow(a *App, v *savedPanels) {
	v.SavedSettings = a.settings.Saved(a.settingsHost())
}

func installSettingsWindow(a *App, v *savedPanels) {
	a.settings.Restore(a.settingsHost(), v.SavedSettings, v.ThemeEditor.ReturnSettings)
}
