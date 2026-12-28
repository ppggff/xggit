package app

// Cross-feature coordination. Convert saved run progress and step errors without executing
// the sequence again.

func captureSequenceProgress(a *App, v *savedPanels) {
	v.CommandSequences = a.snapshotSequences()
}

func installSequenceProgress(a *App, v *savedPanels) {
	a.restoreSequences(v.CommandSequences)
}
