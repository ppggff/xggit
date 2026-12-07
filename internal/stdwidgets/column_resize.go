package stdwidgets

import (
	"maps"

	"github.com/egoist/mygo/ui"
)

// ColumnResize extends one native table column's right edge into its viewport
// while Option is held. Only the component's provisional table layout changes.
type ColumnResize struct {
	header   ui.Rect
	original ui.TableLayout
	scope    string
	dragging bool
	canceled bool
}

func (r *ColumnResize) Active(c *ui.Context, viewport ui.Element) bool {
	if r.dragging || c.Modifiers()&ui.Alt == 0 {
		return r.dragging
	}
	_, _, over := viewport.PointerPosition()
	return over
}

func (r *ColumnResize) Measure(header ui.Element) { r.header = header.Bounds() }

func (r *ColumnResize) Render(c *ui.Context, viewport ui.Element, columns *ui.TableLayout, column, label, scope string, enabled bool) {
	if r.dragging && (r.canceled || !enabled || r.scope != scope) {
		*columns = r.original
		r.dragging, r.canceled = false, false
		c.Invalidate()
		return
	}
	if !enabled || !r.Active(c, viewport) {
		return
	}
	bounds := viewport.Bounds()
	x := r.header.X + r.header.W - bounds.X
	if !r.dragging && (r.header.W <= 0 || x <= 0 || x > bounds.W) {
		return
	}
	const grip = 8
	key := struct{ Column, Scope string }{column, scope}
	edge := ui.Box(c.Key(key)).Absolute().Top(0).Bottom(0).
		Left(min(max(0, x-grip/2), max(0, bounds.W-grip))).Width(grip).ZIndex(2).
		Cursor(ui.CursorResizeEW).Label(label)
	edge.HandleInput(func(e ui.InputEvent) bool {
		if e.Kind == ui.InputPointerUp && e.Canceled && e.Button == 0 {
			r.canceled = true
		}
		return false
	})
	dx, _, held := edge.Dragged()
	if held {
		if !r.dragging {
			r.original, r.scope = *columns, scope
			r.dragging, r.canceled = true, false
		}
		if dx != 0 {
			width := columns.Widths[column]
			if width <= 0 {
				width = r.header.W
			}
			widths := maps.Clone(columns.Widths)
			if widths == nil {
				widths = make(map[string]float32)
			}
			widths[column] = min(10000, max(16, width+dx))
			columns.Widths = widths
			c.Invalidate()
		}
	} else {
		r.dragging, r.canceled = false, false
	}
	edge.Draw(func(p *ui.Painter, rect ui.Rect) {
		color := c.Theme().Border
		if edge.Hovered() || held {
			color = c.Theme().Accent
		}
		p.Fill(ui.Rect{X: rect.X + rect.W/2, Y: rect.Y, W: 1, H: rect.H}, color, 0)
	})
}
