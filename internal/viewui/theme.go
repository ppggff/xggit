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
	return scopedList(c, disabled, "", 0, false)
}

func ListTypeface(c *ui.Context, disabled bool, family string, size float32) ui.Element {
	return scopedList(c, disabled, family, size, true)
}

func scopedList(c *ui.Context, disabled bool, family string, size float32, reading bool) ui.Element {
	theme := *c.Theme()
	if reading {
		// MyGo uses SurfacePressed for an unfocused table selection.
		theme.SurfacePressed = theme.Background.Mix(theme.Accent, .52)
	}
	if disabled {
		theme.SurfaceHover = ui.Transparent
	}
	if family != "" {
		theme.Font = family
	}
	if size != 0 {
		theme.FontSize = size
	}
	return ui.Themed(c, &theme).Background(ui.Transparent).MinWidth(0).MinHeight(0)
}
