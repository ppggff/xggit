package app

// Cross-feature coordination. Restore the catalog draft together with readings for the saved
// repository sources.

import (
	"xggit/internal/workspacesnapshot"
)

func captureCatalogWindow(a *App, v *savedPanels) {
	v.SavedCatalog = a.catalog.Saved(a.catalogHost())
}

func installCatalogWindow(a *App, v *savedPanels) {
	a.catalog.Restore(a.catalogHost(), v.SavedCatalog)
}

func captureSourceReadings(a *App, v *workspaceRecord) {
	v.SourceReadings = a.sourceReadings.Capture()
}

func installSourceReadings(a *App, v *workspaceRecord) {
	a.sourceReadings.Install(v.SourceReadings)
}

func encodeSourceReadings(v *workspaceRecord, out *workspacesnapshot.State) {
	out.SourceReadings = checkpoints.writer.Sources(v.SourceReadings, v.streaming)
}

func decodeSourceReadings(v *workspacesnapshot.State, out *workspaceRecord) {
	out.SourceReadings = checkpoints.session.DecodeSources(v.SourceReadings)
}
