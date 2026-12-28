package catalog

import (
	"xggit/internal/connectionform"
	"xggit/internal/repocatalog"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeCatalogWindow(v *SavedCatalog, out *workspacesnapshot.AppSavedPanels) {
	out.Catalog = encodeCatalogPanel(v.Catalog)
	out.PathInput = v.PathInput
}

func DecodeCatalogWindow(v *workspacesnapshot.AppSavedPanels, out *SavedCatalog) {
	out.Catalog = decodeCatalogPanel(v.Catalog)
	out.PathInput = v.PathInput
}

func encodeCatalogPanel(v SavedWindow) workspacesnapshot.AppCatalogPanelState {
	var out workspacesnapshot.AppCatalogPanelState
	out.CatalogstateState = encodeWindow(v.Window)
	out.ProfileDrafts = workspacecodec.Map(v.ProfileDrafts, func(v0 *connectionform.Draft) *workspacesnapshot.AppProfileDraft {
		return workspacecodec.Pointer(v0, func(v1 connectionform.Draft) workspacesnapshot.AppProfileDraft {
			return workspacecodec.EncodeProfileDraft(v1)
		})
	})
	out.Drafts = workspacecodec.Map(v.Drafts, func(v0 *Draft) *workspacesnapshot.AppCatalogDraft {
		return workspacecodec.Pointer(v0, func(v1 Draft) workspacesnapshot.AppCatalogDraft { return encodeDraft(v1) })
	})
	out.Position = workspacecodec.EncodeListPosition(v.Position)
	out.ScrollX = v.ScrollX
	out.ScrollY = v.ScrollY
	return out
}

func decodeCatalogPanel(v workspacesnapshot.AppCatalogPanelState) SavedWindow {
	var out SavedWindow
	out.Window = decodeWindow(v.CatalogstateState)
	out.ProfileDrafts = workspacecodec.Map(v.ProfileDrafts, func(v0 *workspacesnapshot.AppProfileDraft) *connectionform.Draft {
		return workspacecodec.Pointer(v0, func(v1 workspacesnapshot.AppProfileDraft) connectionform.Draft {
			return workspacecodec.DecodeProfileDraft(v1)
		})
	})
	out.Drafts = workspacecodec.Map(v.Drafts, func(v0 *workspacesnapshot.AppCatalogDraft) *Draft {
		return workspacecodec.Pointer(v0, func(v1 workspacesnapshot.AppCatalogDraft) Draft { return decodeDraft(v1) })
	})
	out.Position = workspacecodec.DecodeListPosition(v.Position)
	out.ScrollX = v.ScrollX
	out.ScrollY = v.ScrollY
	return out
}

func encodeWindow(v Window) workspacesnapshot.CatalogstateState {
	var out workspacesnapshot.CatalogstateState
	out.Section = v.Section
	out.ProfileSelected = v.ProfileSelected
	out.Open = v.Open
	out.Query = v.Query
	out.Mode = v.Mode
	out.Selected = v.Selected
	return out
}

func decodeWindow(v workspacesnapshot.CatalogstateState) Window {
	var out Window
	out.Section = v.Section
	out.ProfileSelected = v.ProfileSelected
	out.Open = v.Open
	out.Query = v.Query
	out.Mode = v.Mode
	out.Selected = v.Selected
	return out
}

func encodeDraft(v Draft) workspacesnapshot.AppCatalogDraft {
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

func decodeDraft(v workspacesnapshot.AppCatalogDraft) Draft {
	var out Draft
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

// ReadingIdentity prioritizes the stable source of an unavailable tab.
// Legacy sessions may still identify the same source by worktree path.
func ReadingIdentity(snapshot repocatalog.Catalog, identity, path string, offline bool, entry, source string) (string, string) {
	if offline && source != "" {
		identity = source
	}
	ref, ok := snapshot.Resolve(identity)
	if !ok {
		ref, ok = snapshot.Resolve(path)
	}
	if ok {
		return ref.EntryID, ref.SourceID
	}
	return entry, source
}
