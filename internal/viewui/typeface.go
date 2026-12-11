package viewui

import "github.com/egoist/mygo/ui"

// Typeface applies an optional region override after the widget's original
// style. Keeping zero values as inheritance preserves each built-in style.
func Typeface(element ui.Element, family string, size float32) ui.Element {
	if family != "" {
		element.Font(family)
	}
	if size != 0 {
		element.FontSize(size)
	}
	return element
}

// TypefaceColumn scopes font metrics as well as rendering to a region.
func TypefaceColumn(c *ui.Context, family string, size float32) ui.Element {
	if family == "" && size == 0 {
		return ui.Column(c)
	}
	theme := *c.Theme()
	if family != "" {
		theme.Font = family
	}
	if size != 0 {
		theme.FontSize = size
	}
	return ui.Themed(c, &theme).Background(ui.Transparent)
}
