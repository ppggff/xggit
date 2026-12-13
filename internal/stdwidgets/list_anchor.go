package stdwidgets

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// ListAnchor preserves an offset within variable-height virtual rows. ScrollTo
// measures the requested row first. Track applies the remaining pixels once
// the row has been laid out.
type ListAnchor struct {
	scroll   ui.ScrollState
	rows     []rowMarker
	target   ListPosition
	pending  bool
	position ListPosition
}

type rowMarker struct {
	index int
	box   ui.Element
}

// The draw callback runs after layout in the same pass as the row builders.
// An expired marker must never contribute the offset of an earlier frame.
func (a *ListAnchor) rowBounds(index int) ui.Rect {
	for _, row := range a.rows {
		if row.index == index && row.box.Valid() {
			return row.box.LayoutBounds()
		}
	}
	return ui.Rect{}
}

func (a *ListAnchor) Restore(s *ui.ListState, pos ListPosition) {
	a.target, a.position, a.pending = pos, pos, true
	RestorePosition(s, pos)
}

func (a *ListAnchor) Row(c *ui.Context, i int) {
	// Reuse storage for a single build pass. Binding a ui.Handle per row
	// would leave a registration in the window long after a row scrolled out.
	if len(a.rows) > 0 && !a.rows[0].box.Valid() {
		a.rows = a.rows[:0]
	}
	box := ui.Box(c.Key("reading-position")).Absolute().Top(0).Start(0).Size(1, 1).PassThrough()
	a.rows = append(a.rows, rowMarker{i, box})
}

func (a *ListAnchor) Position() ListPosition { return a.position }

// ContainVerticalScroll gives a nested scroll viewport first use of the
// vertical wheel. MyGo runs ancestor input handlers (including a Diff
// editor's wheel handler) before its default scroll-container handling.
func ContainVerticalScroll(region ui.Element, scroll *ui.ScrollState) {
	region.HandleInput(func(event ui.InputEvent) bool {
		if event.Kind != ui.InputScroll || event.DY == 0 || event.Mods != 0 || math.Abs(float64(event.DX)) > math.Abs(float64(event.DY)) {
			return false
		}
		scroll.Y = min(scroll.MaxY, max(0, scroll.Y+event.DY))
		return true
	})
}

func (a *ListAnchor) ContainVerticalScroll(region ui.Element) {
	ContainVerticalScroll(region, &a.scroll)
}

func (a *ListAnchor) Track(c *ui.Context, s *ui.ListState, list ui.Element) {
	list.TrackScroll(&a.scroll).DrawOver(func(_ *ui.Painter, bounds ui.Rect) {
		first, last := s.Visible()
		if first > last {
			return
		}
		if a.pending {
			if !a.target.Following {
				if row := a.rowBounds(a.target.Row); row.H > 0 {
					delta := row.Y - bounds.Y + float32(a.target.Offset)
					next := max(float32(0), min(a.scroll.MaxY, a.scroll.Y+delta))
					if math.Abs(float64(next-a.scroll.Y)) > .1 {
						a.scroll.Y = next
						a.pending = false
						c.Invalidate()
						return
					}
				}
			}
			a.pending = false
		}
		pos := SnapshotPosition(s)
		if row := a.rowBounds(first); row.H > 0 {
			pos.Offset = max(0, float64(bounds.Y-row.Y))
		}
		// Layout coordinates use float32; retain the saved offset across equivalent paints.
		if pos.Row == a.position.Row && math.Abs(pos.Offset-a.position.Offset) < 0.001 {
			pos.Offset = a.position.Offset
		}
		if a.position != pos {
			a.position = pos
			c.Invalidate()
		}
	})
}

// TrackTable measures against the body below a standard table header. Table
// owns its inner scroll container; a one-shot row marker can scroll itself
// into that container through the public ScrollIntoView API.
func (a *ListAnchor) TrackTable(c *ui.Context, s *ui.ListState, table ui.Element) {
	inset := c.Theme().Space(8) + 1
	table.Draw(func(_ *ui.Painter, box ui.Rect) {
		first, last := s.Visible()
		if first > last {
			return
		}
		if a.pending {
			return
		}
		pos := SnapshotPosition(s)
		if rect := a.rowBounds(first); rect.H > 0 {
			pos.Offset = max(0, float64(box.Y+inset-rect.Y))
		}
		// Layout coordinates use float32; retain the saved offset across equivalent paints.
		if pos.Row == a.position.Row && math.Abs(pos.Offset-a.position.Offset) < 0.001 {
			pos.Offset = a.position.Offset
		}
		if a.position != pos {
			a.position = pos
			c.Invalidate()
		}
	})
}

func (a *ListAnchor) TableRow(c *ui.Context, i int) {
	a.Row(c, i)
	if a.pending && (a.target.Row == i || a.target.Following) {
		a.pending = false
		if a.target.Offset > 0 && !a.target.Following {
			ui.Box(c.Key("restore-row-offset")).Absolute().Start(0).Top(float32(a.target.Offset)).Size(1, 1).PassThrough().ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart})
		}
	}
}
