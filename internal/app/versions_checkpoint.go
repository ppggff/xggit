package app

// Cross-feature coordination. Reconcile the version picker and its file selection with the
// restored repository.

func captureVersionsWindow(a *App, v *savedPanels) {
	v.VersionFiles = a.versions.Save(a.versionsHost())
}

func installVersionsWindow(a *App, v *savedPanels) {
	a.resume.awaitPicker(v.VersionFiles, a.versions.State.Epoch())
}

func capturePendingPickerCleanup(a *App, v *workspaceRecord) {
	a.discardReplacedPickerRestore()
}

func captureUnconsumedPicker(a *App, v *workspaceRecord) {
	if pending, ok := a.resume.versionFiles.Current(a.versions.State.Epoch()); ok {
		v.Panels.VersionFiles = pending
	}
}

// Only the picker needs a restored repository owner. All application drafts
// are installed before input admission; this delayed installation cannot replace
// a picker that has accepted an intervening interaction (its existing epoch).
func installPendingVersionFiles(a *App, _ *savedPanels) {
	a.discardReplacedPickerRestore()
	if pending, ok := a.resume.takePicker(a.versions.State.Epoch(), a.openJob.Busy, len(a.openQueue)); ok {
		a.restoreVersions(pending)
	}
}

func (a *App) discardReplacedPickerRestore() {
	if a.resume.replacedPicker(a.versions.State.Epoch()) {
		a.resume.discardPendingPose("version-files/revision", "version-files/query")
	}
}
