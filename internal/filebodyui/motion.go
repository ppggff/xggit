package filebodyui

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// DiffState deliberately exposes no writable side editor. Resolve the already
// published selection using public text geometry, then install only viewport
// values. This does not execute Find/GoTo or change the selected match.
func (n *native) revealDiff(c *ui.Context) {
	d := n.diff
	reading := d.SnapshotReading()
	side := 1
	buffer := d.New
	if reading.OldActive {
		side, buffer = 0, d.Old
	}
	sels := reading.Sides[side].Selections
	if len(sels) == 0 {
		n.motionPending = false
		return
	}
	head := sels[len(sels)-1].Head
	reading.Y = d.CenterReading(editor.DiffSide(side), buffer.Pos(head).Line)
	reading.Sides[side].Y = reading.Y
	if d.Wrap {
		reading.Sides[side].X = 0
	} else {
		text := buffer.Snapshot()
		head := max(0, min(sels[len(sels)-1].Head, text.Len()))
		line := text.LineOf(head)
		x := lineCaretX(text.Line(line), head-text.LineStart(line), d.TabSize, d.Font)
		width := n.viewport.Bounds(c).W
		if d.Layout == editor.DiffSplit {
			width = (width - 1) / 2
		}
		// Reserve a conservative strip for the native gutter. Avoid disturbing
		// a caret already inside this strip's safe text area.
		left := reading.Sides[side].X
		if x < left || x > left+max(float32(24), width-100) {
			reading.Sides[side].X = max(float32(0), x-24)
		}
	}
	d.RestoreReading(reading)
	n.motionPending = false
}

// The file reader has no inlays. Mirror the SDK's bounded tab display and
// 2048-byte shaping pieces, using public shaping rather than measuring a
// prefix (which loses bidi and combining-mark geometry).
func lineCaretX(line string, byteColumn, tabSize int, font ui.Font) float32 {
	if font.Family == "" {
		font.Family = "monospace"
	}
	if tabSize <= 0 {
		tabSize = 4
	}
	tabSize = min(tabSize, 16)
	byteColumn = max(0, min(byteColumn, len(line)))
	for byteColumn < len(line) && !utf8.RuneStart(line[byteColumn]) {
		byteColumn--
	}
	var display strings.Builder
	column, at := 0, 0
	for i, r := range line {
		if i == byteColumn {
			at = display.Len()
		}
		if r == '\t' {
			spaces := tabSize - column%tabSize
			if column >= 256 {
				spaces = 1
			}
			display.WriteString(strings.Repeat(" ", spaces))
			column += spaces
		} else {
			display.WriteRune(r)
			column++
		}
	}
	if byteColumn == len(line) {
		at = display.Len()
	}
	text := display.String()
	var x float32
	for from := 0; ; {
		to := min(from+2048, len(text))
		for to < len(text) && !utf8.RuneStart(text[to]) {
			to++
		}
		if at < to || to == len(text) {
			units := 0
			for _, r := range text[from:at] {
				units += utf16.RuneLen(r)
			}
			return x + ui.ShapeText(text[from:to], font, 0).Caret(units).X
		}
		// SDK long-line pieces are positioned by individual rune advances;
		// only the piece containing the caret is shaped as a whole.
		for _, r := range text[from:to] {
			if r < ' ' {
				continue
			}
			w, _ := ui.ShapeText(string(r), font, 0).Size()
			x += w
		}
		from = to
	}
}
