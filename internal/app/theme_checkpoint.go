// Cross-feature coordination. Bridge this owner's checkpoint to the
// original workspace schema without replaying its commands.
package app

import (
	"xggit/internal/feature/theme"
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func captureThemeWindow(a *App, v *savedPanels) {
	saved := a.themes.Saved(a.themeHost()).Save()
	v.ThemeEditor, v.ThemeEditorX, v.ThemeEditorY = saved.ThemeEditor, saved.ThemeEditorX, saved.ThemeEditorY
}

func installThemeWindow(a *App, v *savedPanels) {
	a.themes.Restore(theme.RestorePanel(theme.SavedPanel{ThemeEditor: v.ThemeEditor, ThemeEditorX: v.ThemeEditorX, ThemeEditorY: v.ThemeEditorY}))
	a.refreshTheme()
}

func encodeThemeWindow(v *savedPanels, out *workspacesnapshot.AppSavedPanels) {
	out.ThemeEditor = workspacecodec.EncodeThemeState(v.ThemeEditor)
	out.ThemeEditorX = v.ThemeEditorX
	out.ThemeEditorY = v.ThemeEditorY
}

func decodeThemeWindow(v *workspacesnapshot.AppSavedPanels, out *savedPanels) {
	out.ThemeEditor = workspacecodec.DecodeThemeState(v.ThemeEditor)
	out.ThemeEditorX = v.ThemeEditorX
	out.ThemeEditorY = v.ThemeEditorY
}
