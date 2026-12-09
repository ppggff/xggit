package viewui

import "github.com/egoist/mygo/ui"

// InstallTheme gives the native render tree its own palette. The argument is a
// value: Context.Theme can never expose the Core's compiled theme pointer.
func InstallTheme(c *ui.Context, value ui.Theme) {
	c.SetTheme(&value)
}

// ListHover scopes the native row hover color to a single list. MyGo uses
// separate colors for selected and pressed rows.
func ListHover(c *ui.Context, disabled bool) ui.Element {
	theme := *c.Theme()
	if disabled {
		theme.SurfaceHover = ui.Transparent
	}
	return ui.Themed(c, &theme).Background(ui.Transparent).MinWidth(0).MinHeight(0)
}
