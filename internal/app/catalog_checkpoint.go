// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"xggit/internal/connectionform"
	"xggit/internal/feature/catalog"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureCatalogWindow(a *App, v *savedPanels) {
	v.SavedCatalog = a.catalog.Saved(a.catalogHost())
}

func installCatalogWindow(a *App, v *savedPanels) {
	a.catalog.Restore(a.catalogHost(), v.SavedCatalog)
}

func encodeCatalogWindow(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.Catalog = encodeAppCatalogPanelState(v.Catalog)
	out.PathInput = v.PathInput
}

func decodeCatalogWindow(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.Catalog = decodeAppCatalogPanelState(v.Catalog)
	out.PathInput = v.PathInput
}

func encodeAppCatalogPanelState(v catalog.SavedWindow) workspacesnapshot.AppCatalogPanelState {
	var out workspacesnapshot.AppCatalogPanelState
	out.CatalogstateState = encodeCatalogstateState(v.Window)
	out.ProfileDrafts = workspacecodec.Map(v.ProfileDrafts, func(v0 *connectionform.Draft) *workspacesnapshot.AppProfileDraft {
		return workspacecodec.Pointer(v0, func(v1 connectionform.Draft) workspacesnapshot.AppProfileDraft {
			return workspacecodec.EncodeProfileDraft(v1)
		})
	})
	out.Drafts = workspacecodec.Map(v.Drafts, func(v0 *catalog.Draft) *workspacesnapshot.AppCatalogDraft {
		return workspacecodec.Pointer(v0, func(v1 catalog.Draft) workspacesnapshot.AppCatalogDraft { return encodeAppCatalogDraft(v1) })
	})
	out.Position = workspacecodec.EncodeListPosition(v.Position)
	out.ScrollX = v.ScrollX
	out.ScrollY = v.ScrollY
	return out
}

func decodeAppCatalogPanelState(v workspacesnapshot.AppCatalogPanelState) catalog.SavedWindow {
	var out catalog.SavedWindow
	out.Window = decodeCatalogstateState(v.CatalogstateState)
	out.ProfileDrafts = workspacecodec.Map(v.ProfileDrafts, func(v0 *workspacesnapshot.AppProfileDraft) *connectionform.Draft {
		return workspacecodec.Pointer(v0, func(v1 workspacesnapshot.AppProfileDraft) connectionform.Draft {
			return workspacecodec.DecodeProfileDraft(v1)
		})
	})
	out.Drafts = workspacecodec.Map(v.Drafts, func(v0 *workspacesnapshot.AppCatalogDraft) *catalog.Draft {
		return workspacecodec.Pointer(v0, func(v1 workspacesnapshot.AppCatalogDraft) catalog.Draft { return decodeAppCatalogDraft(v1) })
	})
	out.Position = workspacecodec.DecodeListPosition(v.Position)
	out.ScrollX = v.ScrollX
	out.ScrollY = v.ScrollY
	return out
}

func encodeCatalogstateState(v catalog.Window) workspacesnapshot.CatalogstateState {
	var out workspacesnapshot.CatalogstateState
	out.Section = v.Section
	out.ProfileSelected = v.ProfileSelected
	out.Open = v.Open
	out.Query = v.Query
	out.Mode = v.Mode
	out.Selected = v.Selected
	return out
}

func decodeCatalogstateState(v workspacesnapshot.CatalogstateState) catalog.Window {
	var out catalog.Window
	out.Section = v.Section
	out.ProfileSelected = v.ProfileSelected
	out.Open = v.Open
	out.Query = v.Query
	out.Mode = v.Mode
	out.Selected = v.Selected
	return out
}

func encodeAppCatalogDraft(v catalog.Draft) workspacesnapshot.AppCatalogDraft {
	var out workspacesnapshot.AppCatalogDraft
	out.Baseline = v.Baseline
	out.Connection = v.Connection
	out.Execution = v.Execution
	out.Kind = v.Kind
	out.Path = v.Path
	out.Name = v.Name
	out.Group = v.Group
	out.Host = v.Host
	out.User = v.User
	out.Port = v.Port
	out.Git = v.Git
	out.Python = v.Python
	out.Adapter = v.Adapter
	out.Favorite = v.Favorite
	return out
}

func decodeAppCatalogDraft(v workspacesnapshot.AppCatalogDraft) catalog.Draft {
	var out catalog.Draft
	out.Baseline = v.Baseline
	out.Connection = v.Connection
	out.Execution = v.Execution
	out.Kind = v.Kind
	out.Path = v.Path
	out.Name = v.Name
	out.Group = v.Group
	out.Host = v.Host
	out.User = v.User
	out.Port = v.Port
	out.Git = v.Git
	out.Python = v.Python
	out.Adapter = v.Adapter
	out.Favorite = v.Favorite
	return out
}

func captureSourceReadings(a *App, v *workspaceRecord) {
	v.SourceReadings = a.sourceReadings
}

func installSourceReadings(a *App, v *workspaceRecord) {
	a.sourceReadings = v.SourceReadings
}

func encodeSourceReadings(v *workspaceRecord, out *workspacesnapshot.State) {
	out.SourceReadings = workspacecodec.Map(v.SourceReadings, v.encodeSession)
}

func decodeSourceReadings(v *workspacesnapshot.State, out *workspaceRecord) {
	out.SourceReadings = workspacecodec.Map(v.SourceReadings, decodeAppSavedSession)
}
