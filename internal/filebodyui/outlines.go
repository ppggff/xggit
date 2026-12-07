package filebodyui

import "xggit/internal/stdreader"

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/filebodyview"
	"xggit/internal/viewui"
)

func (n *native) paintMarks(p *ui.Painter, rect ui.Rect, accent ui.Color) {
	marks := n.frame.Marks()
	n.markVisibility = nil
	if len(marks) == 0 {
		return
	}
	n.markVisibility = make([]filebodyview.MarkStatus, 0, len(marks))
	mappings := map[string][]int{}
	for _, mark := range marks {
		var outline stdreader.LineOutline
		switch {
		case mark.Region:
			outline = stdreader.LineOutline{Bounds: rect, Complete: true}
		case n.kind == "source" && mark.Side == "source":
			outline = n.code.OutlineLines(mark.Start-1, mark.End-1, p.Visible())
		case n.kind == "diff" && (mark.Side == "old" || mark.Side == "new"):
			lines, ok := mappings[mark.Side]
			if !ok {
				lines = filebodyview.CommentLines(n.frame.Document(), mark.Side == "old")
				mappings[mark.Side] = lines
			}
			first, last := -1, -1
			for i, line := range lines {
				if line == mark.Start {
					first = i
				}
				if line == mark.End {
					last = i
					break
				}
			}
			side := editor.DiffNew
			if mark.Side == "old" {
				side = editor.DiffOld
			}
			outline = n.diff.OutlineLines(editor.DiffLineRange{Side: side, Start: first, End: last}, p.Visible())
		}
		status := "offscreen"
		if outline.Bounds.W > 0 && outline.Bounds.H > 0 {
			status = "partially_visible"
			if outline.Complete {
				status = "visible"
			}
			if n.kind != "diff" || mark.Region {
				viewui.PaintOutline(p, outline.Bounds, mark.Layer, accent)
			}
		}
		n.markVisibility = append(n.markVisibility, filebodyview.MarkStatus{Number: mark.Number, Visibility: status})
	}
}
