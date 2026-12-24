package app

import (
	"slices"
	"testing"

	"xggit/internal/colors"
	"xggit/internal/feature/theme"
	"xggit/internal/themeedit"
)

// themeShown is the theme editor as the workspace file has it.
func themeShown(a *App) themeedit.State {
	return themeedit.CloneState(a.themes.Saved(a.themeHost()).Editor)
}

func themeReport(a *App) theme.Report { return a.themes.Report(a.themeHost()) }

// changeTheme replaces what the editor holds without a command.
func changeTheme(a *App, change func(*themeedit.State)) {
	saved := a.themes.Saved(a.themeHost())
	saved.Editor = themeedit.CloneState(saved.Editor)
	change(&saved.Editor)
	a.themes.Restore(saved)
}

func typeThemeColor(t *testing.T, a *App, hex string) {
	t.Helper()
	changeTheme(a, func(e *themeedit.State) { e.Hex = hex })
}

func themeRoleModified(a *App, role string) bool {
	return slices.Contains(themeReport(a).ModifiedRoles, role)
}

func themeWarning(d themeedit.Definition) string {
	warning, _, _ := colors.Contrast(d, func(key string) string { return key })
	return warning
}

// themePalettes are the built-in themes as a file is read against them.
func themePalettes() map[string]themeedit.Palette {
	all := map[string]themeedit.Palette{}
	for _, builtin := range colors.Builtin {
		defaults, roles := colors.Defaults(builtin.ID)
		all[builtin.ID] = themeedit.Palette{Name: builtin.Label, Defaults: defaults, Roles: roles}
	}
	return all
}
