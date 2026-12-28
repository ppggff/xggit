package theme

import (
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeThemeWindow(v *SavedPanel, out *workspacesnapshot.AppSavedPanels) {
	out.ThemeEditor = workspacecodec.EncodeThemeState(v.ThemeEditor)
	out.ThemeEditorX = v.ThemeEditorX
	out.ThemeEditorY = v.ThemeEditorY
}

func DecodeThemeWindow(v *workspacesnapshot.AppSavedPanels, out *SavedPanel) {
	out.ThemeEditor = workspacecodec.DecodeThemeState(v.ThemeEditor)
	out.ThemeEditorX = v.ThemeEditorX
	out.ThemeEditorY = v.ThemeEditorY
}
