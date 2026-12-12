package viewui

import "github.com/egoist/mygo/ui"

// ChoiceList reserves room for the popover's fixed filter and both insets.
// Manual scrolling stays untouched until the cursor, filter or viewport changes.
func ChoiceList(c *ui.Context, anchor ui.Element, filter string, selected, count int, rowHeight, gap float32) (ui.Element, bool) {
	_, h := c.Size()
	b := anchor.Bounds()
	room := max(b.Y, h-b.Y-b.H)
	limit := max(rowHeight, room-max(58, c.Theme().FontSize+45))
	visible := min(count, max(1, int((limit+gap)/(rowHeight+gap))))
	height := float32(visible)*(rowHeight+gap) - gap
	list := ui.Scroll(c).FillWidth().Height(max(rowHeight, height))
	type cursor struct {
		filter string
		index  int
		height float32
	}
	old := ui.Local(list, "last-choice", func() cursor { return cursor{index: -1} })
	reveal := old.filter != filter || old.index != selected || old.height != height
	old.filter, old.index, old.height = filter, selected, height
	return list, reveal
}
