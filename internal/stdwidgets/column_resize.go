package stdwidgets

import (
	"maps"
	"slices"

	"github.com/egoist/mygo/ui"
)

type columnEdge struct {
	column ui.TableColumn
	label  string
	bounds ui.Rect
}

// ColumnResize extends the measured column edges into the table viewport while
// Option is held. Only the component's provisional table layout changes.
type ColumnResize struct {
	edges    []columnEdge
	original ui.TableLayout
	scope    string
	dragging string
	canceled bool
}

func (r *ColumnResize) Active(c *ui.Context, viewport ui.Element) bool {
	if r.dragging != "" || c.Modifiers()&ui.Alt == 0 {
		return r.dragging != ""
	}
	_, _, over := viewport.PointerPosition()
	return over
}

func (r *ColumnResize) Measure(header ui.Element, column ui.TableColumn, label string) {
	r.edges = append(r.edges, columnEdge{column, label, header.Bounds()})
}

func (r *ColumnResize) Render(c *ui.Context, viewport ui.Element, columns *ui.TableLayout, scope string, enabled bool) {
	edges := r.edges
	r.edges = r.edges[:0]
	if r.dragging != "" && (r.canceled || !enabled || r.scope != scope ||
		!slices.ContainsFunc(edges, func(edge columnEdge) bool { return edge.column.ID == r.dragging })) {
		*columns = r.original
		r.dragging, r.canceled = "", false
		c.Invalidate()
		return
	}
	if !enabled || !r.Active(c, viewport) {
		return
	}
	dragging := r.dragging
	for i, edge := range edges {
		if dragging == "" || dragging == edge.column.ID {
			r.renderEdge(c, viewport.Bounds(), columns, edge, edges[:i], scope)
			if r.dragging != "" {
				break
			}
		}
	}
}

func (r *ColumnResize) renderEdge(c *ui.Context, viewport ui.Rect, columns *ui.TableLayout, target columnEdge, preceding []columnEdge, scope string) {
	column := target.column
	x := target.bounds.X + target.bounds.W - viewport.X
	if r.dragging == "" && (target.bounds.W <= 0 || x <= 0 || x > viewport.W) {
		return
	}
	const grip = 8
	key := struct{ Column, Scope string }{column.ID, scope}
	edge := ui.Box(c.Key(key)).Absolute().Top(0).Bottom(0).
		Left(min(max(0, x-grip/2), max(0, viewport.W-grip))).Width(grip).ZIndex(2).
		Cursor(ui.CursorResizeEW).Label(target.label)
	edge.HandleInput(func(e ui.InputEvent) bool {
		if e.Kind == ui.InputPointerUp && e.Canceled && e.Button == 0 && r.dragging == column.ID && r.scope == scope {
			r.canceled = true
		}
		return false
	})
	dx, _, held := edge.Dragged()
	if held {
		if r.dragging == "" {
			r.original, r.scope = *columns, scope
			r.dragging, r.canceled = column.ID, false
		}
		if dx != 0 {
			width := columns.Widths[column.ID]
			if width <= 0 {
				width = target.bounds.W
			}
			widths := maps.Clone(columns.Widths)
			if widths == nil {
				widths = make(map[string]float32)
			}
			// Match the native header grip. A flexible column before this
			// edge keeps its current width so the edge follows the pointer.
			for _, before := range preceding {
				if before.column.Width <= 0 && widths[before.column.ID] == 0 && before.bounds.W > 0 {
					widths[before.column.ID] = before.bounds.W
				}
			}
			widths[column.ID] = min(10000, max(16, width+dx))
			columns.Widths = widths
			c.Invalidate()
		}
	} else if r.dragging == column.ID {
		r.dragging, r.canceled = "", false
	}
	edge.Draw(func(p *ui.Painter, rect ui.Rect) {
		color := c.Theme().Border
		if edge.Hovered() || held {
			color = c.Theme().Accent
		}
		p.Fill(ui.Rect{X: rect.X + rect.W/2, Y: rect.Y, W: 1, H: rect.H}, color, 0)
	})
}
