package stdwidgets

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// ListAnchor preserves an offset within variable-height virtual rows. Native
// ScrollTo first measures the requested row; TrackScroll installs the remaining
// pixels against its actual top. Only rendered rows have a geometry handle.
type ListAnchor struct {
	scroll   ui.ScrollState
	rows     map[int]*ui.Handle
	target   ListPosition
	pending  bool
	position ListPosition
}

func (a *ListAnchor) Restore(s *ui.ListState, pos ListPosition) {
	a.target, a.position, a.pending = pos, pos, true
	RestorePosition(s, pos)
}

func (a *ListAnchor) Row(c *ui.Context, i int) {
	if a.rows == nil {
		a.rows = map[int]*ui.Handle{}
	}
	h := a.rows[i]
	if h == nil {
		h = &ui.Handle{}
		a.rows[i] = h
	}
	ui.Box(c.Key("reading-position")).Absolute().Top(0).Start(0).Size(1, 1).PassThrough().Bind(h)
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
		for i := range a.rows {
			if i < first-2 || i > last+2 {
				delete(a.rows, i)
			}
		}
		if a.pending {
			if h := a.rows[a.target.Row]; h != nil && !a.target.Following {
				if row := h.Bounds(c); row.H > 0 {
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
		if h := a.rows[first]; h != nil {
			if row := h.Bounds(c); row.H > 0 {
				pos.Offset = max(0, float64(bounds.Y-row.Y))
			}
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
		for i := range a.rows {
			if i < first-2 || i > last+2 {
				delete(a.rows, i)
			}
		}
		if a.pending {
			return
		}
		pos := SnapshotPosition(s)
		if h := a.rows[first]; h != nil {
			if rect := h.Bounds(c); rect.H > 0 {
				pos.Offset = max(0, float64(box.Y+inset-rect.Y))
			}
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
