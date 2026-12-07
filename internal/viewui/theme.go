package viewui

import "github.com/egoist/mygo/ui"

// InstallTheme gives the native render tree its own palette. The argument is a
// value: Context.Theme can never expose the Core's compiled theme pointer.
func InstallTheme(c *ui.Context, value ui.Theme) {
	c.SetTheme(&value)
}
