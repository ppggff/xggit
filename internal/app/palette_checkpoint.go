package app

// Cross-feature coordination. Transfer palette and library values to the saved panels without
// invoking a command.

func captureCommandWindow(a *App, v *savedPanels) {
	v.Commands = a.snapshotCommandPanel()
}

func installCommandWindow(a *App, v *savedPanels) {
	a.restoreCommandPanel(v.Commands)
}

func captureLibraryWindow(a *App, v *savedPanels) {
	v.CommandLibrary = a.commandLibrary.Save()
}

func installLibraryWindow(a *App, v *savedPanels) {
	a.commandLibrary = a.commandLibrary.Restore(v.CommandLibrary)
}

func captureDefinitionDrafts(a *App, v *savedPanels) {
	v.CommandDefinitions = a.commandBook.snapshotDrafts()
}

func installDefinitionDrafts(a *App, v *savedPanels) {
	a.commandBook.restoreDrafts(v.CommandDefinitions)
}

func installLegacyDefinitionFocus(a *App, v *savedPanels) {
	if key, ok := a.commandBook.LegacyDefinitionFocus(a.resume.input.Restoring()); ok {
		a.resume.restoreDefinitionFocus(key)
	}
}

func captureActiveCommandLayout(a *App, v *workspaceRecord) {
	a.captureCommandLayout()
}
