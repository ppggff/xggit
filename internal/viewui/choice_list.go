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

// RecordList keeps a transient keyboard cursor, never a command or row owner.
// A changed filter starts a new selection. A changed roster cannot inherit
// the old highlighted action by row number.
func RecordList(c *ui.Context, anchor, input ui.Element, filter string, ids []string, composing bool) (ui.Element, int, bool, bool) {
	_, h := c.Size()
	b := anchor.Bounds()
	room := max(b.Y, h-b.Y-b.H)
	limit := min(float32(340), max(float32(32), room-92))
	list := ui.Scroll(c).MaxHeight(limit).FillWidth()
	type cursor struct {
		query, id string
		limit     float32
	}
	state := ui.Local(list, "record-cursor", func() cursor { return cursor{} })
	index := -1
	if state.query == filter && state.id != "" {
		for i, id := range ids {
			if state.id == id {
				index = i
				break
			}
		}
	}
	changed := state.query != filter || state.limit != limit
	if index < 0 && len(ids) == 1 {
		index = 0
	}
	if !composing && len(ids) > 0 {
		if input.Shortcut(0, ui.KeyDown) {
			index = min(index+1, len(ids)-1)
		}
		if input.Shortcut(0, ui.KeyUp) {
			if index < 0 {
				index = len(ids) - 1
			} else {
				index = max(index-1, 0)
			}
		}
	}
	id := ""
	if index >= 0 {
		id = ids[index]
	}
	reveal := changed || id != state.id
	submit := !composing && !input.Changed() && input.Submitted() && id != "" && id == state.id && state.query == filter
	state.id, state.query, state.limit = id, filter, limit
	return list, index, reveal, submit
}
