package filebodyui

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/collaborationui"
	"xggit/internal/filebodyview"
)

func (n *native) commentRange(values filebodyview.Values, line editor.DiffLineRange) {
	side := "new"
	if line.Side == editor.DiffOld {
		side = "old"
	}
	mapping := filebodyview.CommentLines(n.frame.Document(), line.Side == editor.DiffOld)
	if line.Start < 0 || line.End < line.Start || line.End >= len(mapping) {
		return
	}
	for i := line.Start + 1; i <= line.End; i++ {
		if mapping[i] != mapping[i-1]+1 {
			return
		}
	}
	n.actions = append(n.actions, ReaderAction{Scene: values.Scene, Token: values.Token, DocumentID: values.DocumentID, Mode: "comment.new", Target: side, Line: fmt.Sprint(mapping[line.Start]), Direction: fmt.Sprint(mapping[line.End]), Source: "button"})
}

// Use native annotation slots: their clipping, scrolling and side allocation
// are owned by the Diff layout. Old/new conversations never cover one another.
func (n *native) commentAnnotations(c *ui.Context, root ui.Element, values filebodyview.Values) {
	n.diff.LineSelection = true

	n.diff.OnGutterButton = func(line editor.DiffLineRange) { n.commentRange(values, line) }
	eof := n.diff.Annotations[:0]
	for _, a := range n.diff.Annotations {
		if a.Key == filebodyview.EOFText {
			eof = append(eof, a)
		}
	}
	n.diff.Annotations = eof
	type stripe struct{ Number uint64 }
	for _, m := range n.frame.Marks() {
		if m.Region || m.Side != "old" && m.Side != "new" {
			continue
		}
		side := editor.DiffNew
		if m.Side == "old" {
			side = editor.DiffOld
		}
		lines := filebodyview.CommentLines(n.frame.Document(), side == editor.DiffOld)
		for i, l := range lines {
			if l == m.Start {
				n.diff.Annotations = append(n.diff.Annotations, editor.DiffAnnotation{Side: side, Line: i, Height: 2, Key: stripe{uint64(m.Number)}})
				break
			}
		}
	}
	renderEOF := n.diff.RenderAnnotation
	byKey := map[string]filebodyview.Review{}
	for _, review := range n.frame.Reviews() {
		side := editor.DiffNew
		if review.Side == "old" {
			side = editor.DiffOld
		}
		line := -1
		for i, v := range filebodyview.CommentLines(n.frame.Document(), side == editor.DiffOld) {
			if v == review.Line {
				line = i
				break
			}
		}
		if line < 0 {
			continue
		}
		height := n.commentHeights[review.Key]
		if height == 0 {
			height = 52
		}

		byKey[review.Key] = review
		n.diff.Annotations = append(n.diff.Annotations, editor.DiffAnnotation{Side: side, Line: line, Height: height, Key: review.Key})
	}
	n.diff.RenderAnnotation = func(c *ui.Context, a editor.DiffAnnotation) {
		if _, ok := a.Key.(stripe); ok {
			ink := c.Theme().Focus.Alpha(.72)
			ui.Box(c).Fill().PassThrough().Draw(func(p *ui.Painter, r ui.Rect) {
				// MyGo starts the annotation after the gutter and clips its
				// painter to the editor pane. Use that clip's left edge so the
				// same stripe covers the gutter without crossing the divider.
				left := min(r.X, p.Visible().X)
				r.W += r.X - left
				r.X = left
				p.Fill(r, ink, 0)
			})
			return
		}

		if a.Key == filebodyview.EOFText {
			if renderEOF != nil {
				renderEOF(c, a)
			}
			return
		}
		review, ok := byKey[fmt.Sprint(a.Key)]
		if !ok {
			return
		}
		var input *collaborationui.InputRuntime
		if review.Model.Publish != "" {
			input = &n.commentInput
		}
		actions, height := collaborationui.RenderInline(c, review.Model, input)
		if len(actions) > 0 {
			n.commentActions = append(n.commentActions, CommentReport{Scene: review.Model.Scene, Actions: actions})
		}
		if n.commentHeights == nil {
			n.commentHeights = map[string]float32{}
		}
		if n.commentHeights[review.Key] != height {
			n.commentHeights[review.Key] = height
			c.Invalidate()
		}
	}
}

// ReadCommentInput observes only the requested mounted reader, never a
// different file/scene retained by this runtime.
func (r *Runtime) ReadCommentInput(scene string) (collaborationui.InputCapture, bool) {
	if r == nil {
		return collaborationui.InputCapture{}, false
	}
	n := r.readers[scene]
	if n == nil {
		return collaborationui.InputCapture{}, false
	}
	return n.commentInput.ReadInput()
}
