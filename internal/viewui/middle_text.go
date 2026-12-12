package viewui

import "github.com/egoist/mygo/ui"

// MiddleText keeps both identifying ends of a location visible. Only the
// rendered label is shortened; accessibility and tooltips retain the source.
// The wrapper measures available native geometry and owns no business state.
func MiddleText(c *ui.Context, value string, size float32) ui.Element {
	box := ui.Row(c).FillWidth().MinWidth(0).Clip().Tooltip(value)
	width := box.Bounds().W
	box.Children(func() {
		shown := MiddleFit(c, value, width, size)
		ui.Text(c, shown).FontSize(size).SingleLine().Ellipsis("…").FillWidth().MinWidth(0).Description(value)
	})
	return box
}

// MiddleFit clips the center of a path using the current font metrics.
func MiddleFit(c *ui.Context, value string, width, size float32) string {
	measure := func(s string) float32 {
		w, _ := c.MeasureText(0, ui.Span{Text: s, Size: size})
		return w
	}
	if width <= 0 || measure(value) <= width {
		return value
	}
	runes := []rune(value)
	// Binary search bounds work for long paths as well as long host names;
	// rune boundaries keep Chinese and other UTF-8 text intact.
	lo, hi := 0, len(runes)-1
	fit := "…"
	for lo <= hi {
		n := (lo + hi) / 2
		head, tail := (n+1)/2, n/2
		candidate := string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
		if measure(candidate) <= width {
			fit, lo = candidate, n+1
		} else {
			hi = n - 1
		}
	}
	return fit
}
