package viewui

import "github.com/egoist/mygo/ui"

// PaintOutline uses only the painter. It adds no layout, interaction or focus node.
func PaintOutline(p *ui.Painter, bounds ui.Rect, layer int, accent ui.Color) {
	inset := float32(2 + 2*(layer%4))
	if bounds.W <= inset*2+4 || bounds.H <= inset*2+4 {
		inset = 1
	}
	r := ui.Rect{X: bounds.X + inset, Y: bounds.Y + inset, W: bounds.W - 2*inset, H: bounds.H - 2*inset}
	if r.W > 2 && r.H > 2 {
		p.Stroke(r, accent.Alpha(0.55), 4, 1.5)
	}
}
