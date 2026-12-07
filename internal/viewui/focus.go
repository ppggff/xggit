package viewui

import (
	"github.com/egoist/mygo/ui"
	"slices"
)

// FocusGroup retains actual component focus when a frozen event node changes
// version. It stores no selection, draft or desired business action. A new
// owner scene, a removed target or user focus elsewhere never gains focus.
type FocusGroup struct {
	scene, value, actual string
	seen                 []string
}

func (g *FocusGroup) Begin(c *ui.Context, scene string) {
	if g.scene != scene {
		g.value, g.actual = "", ""
	} else {
		g.actual = ui.FocusedValue(c, &g.value)
	}
	g.scene = scene
	g.seen = g.seen[:0]
}
func (g *FocusGroup) Bind(c *ui.Context, element ui.Element, key string, enabled bool) ui.Element {
	if !enabled {
		return element
	}
	g.seen = append(g.seen, key)
	element.FocusBind(&g.value, key)
	if g.actual == key {
		element.Focus()
	}
	return element
}
func (g *FocusGroup) End() {
	if !slices.Contains(g.seen, g.value) {
		g.value = ""
	}
}
