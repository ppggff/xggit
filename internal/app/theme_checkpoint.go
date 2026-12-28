package app

// Cross-feature coordination. Map the theme editor's saved window to the panel record.

import (
	"xggit/internal/feature/theme"
)

func captureThemeWindow(a *App, v *savedPanels) {
	v.savedTheme = a.themes.Saved(a.themeHost()).Save()
}

func installThemeWindow(a *App, v *savedPanels) {
	a.themes.Restore(theme.RestorePanel(v.savedTheme))
	a.refreshTheme()
}
