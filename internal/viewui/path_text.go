package viewui

import (
	"github.com/egoist/mygo/ui"
	"strings"
)

// A hint is a unique suffix of a repeated basename. Preserve the differing
// directory and the filename before spending any width on shared ancestors.
func FileLabel(c *ui.Context, full, hint string, width, size float32, font string) string {
	measure := func(v string) float32 { w, _ := c.MeasureText(0, ui.Span{Text: v, Size: size, Font: font}); return w }
	if width <= 0 || measure(full) <= width {
		return full
	}
	base := full[strings.LastIndexByte(full, '/')+1:]
	if hint == "" {
		return MiddleFit(c, base, width, size)
	}
	if measure(hint) <= width {
		return hint
	}
	dir, rest, _ := strings.Cut(hint, "/")
	if strings.Contains(rest, "/") {
		dir += "/…"
	}
	prefix := dir + "/"
	if measure(prefix) > width*.55 {
		prefix = MiddleFit(c, dir, width*.45, size) + "/"
	}
	return prefix + MiddleFit(c, base, max(1, width-measure(prefix)), size)
}
