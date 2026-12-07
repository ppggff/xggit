package stdreader

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestChangeRailStaysFixedWhileLongLinesScroll(t *testing.T) {
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		t.Run(fmt.Sprint(layout), func(t *testing.T) {
			tail := strings.Repeat("MMMMMMMM        iiiii     ", 30) + " end"
			d := &DiffState{DiffState: editor.DiffState{Layout: layout, LineSelection: true, Font: ui.Font{Family: "monospace", Size: 14}, LineHeight: 1.4}, FixedIndicators: true}
			d.SetPatch(editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 1, NewStart: 1, OldLines: 3, NewLines: 3, Lines: []string{" first", "-removed " + tail, "+added " + tail, " last"}}}})
			tt := ui.NewTester(func(c *ui.Context) { DiffView(c, d).Fill() }, 600, 220)
			tt.Frame()
			width := 12
			if layout == editor.DiffSplit {
				width = 22
			}
			pixels := func(img *image.RGBA, x, w, y, h int) []byte {
				var data []byte
				for row := y; row < y+h; row++ {
					i := img.PixOffset(x, row)
					data = append(data, img.Pix[i:i+w*4]...)
				}
				return data
			}
			before := tt.Image()
			oldY, newY := int(d.LineTop(editor.DiffOld, 1)), int(d.LineTop(editor.DiffNew, 1))
			y0, y1 := min(oldY, newY), max(oldY, newY)+20
			signs := pixels(before, 0, width, y0, y1-y0)
			for _, delta := range []float32{143, 15000} {
				tt.Scroll(200, float32(newY+10), delta, 0)
				if layout == editor.DiffSplit {
					tt.Scroll(480, float32(newY+10), delta, 0)
				}
				after := tt.Image()
				if !bytes.Equal(signs, pixels(after, 0, width, y0, y1-y0)) {
					t.Fatal("signs moved with text")
				}
				if bytes.Equal(pixels(before, 100, 130, y0, y1-y0), pixels(after, 100, 130, y0, y1-y0)) {
					t.Fatal("horizontal scroll had no observable effect")
				}
				before = after
			}
			fg := func(x, y int) bool { c := before.RGBAAt(x, y); bg := before.RGBAAt(0, y); return c != bg }
			x := 6
			if layout == editor.DiffSplit {
				x = 16
			}
			if !fg(4, oldY+10) || fg(6, oldY+8) || !fg(x, newY+8) || !fg(x-2, newY+10) {
				t.Fatalf("missing old minus or new plus: old=%d new=%d", oldY, newY)
			}
			// The editor's own number gutter is still the selection target.
			gutter := width + 12
			tt.ClickAt(float32(gutter), float32(oldY+10))
			selected, ok := d.SelectedLines()
			if !ok || selected.Side != editor.DiffOld || selected.Start != 1 {
				t.Fatalf("old gutter selects wrong line: %+v %v", selected, ok)
			}
			var comments []editor.DiffLineRange
			d.OnGutterButton = func(row editor.DiffLineRange) { comments = append(comments, row) }
			d.RenderGutterButton = func(_ *ui.Context, button ui.Element, _ editor.DiffLineRange) { button.Label("Comment on line") }
			commentSide, commentY := editor.DiffOld, oldY
			if layout == editor.DiffUnified {
				commentSide, commentY = editor.DiffNew, newY
			}
			tt.Move(float32(gutter), float32(commentY+10))
			tt.Frame()
			if err := tt.Click("Comment on line"); err != nil {
				t.Fatal(err)
			}
			if len(comments) != 1 || comments[0] != (editor.DiffLineRange{Side: commentSide, Start: 1, End: 1}) {
				t.Fatalf("inline comment targeted %+v", comments)
			}
		})
	}
}

func TestChangeRailUsesLiveDiffColors(t *testing.T) {
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		t.Run(fmt.Sprint(layout), func(t *testing.T) {
			window := ui.DarkTheme()
			d := &DiffState{DiffState: editor.DiffState{Layout: layout, Font: ui.Font{Size: 14}, LineHeight: 1.5}, FixedIndicators: true}
			d.SetPatch(editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 1, NewStart: 1, OldLines: 1, NewLines: 1, Lines: []string{"-old", "+new"}}}})
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(window); DiffView(c, d).Fill() }, 420, 160)
			tt.SetScale(2)
			check := func(old, newColor ui.Color) {
				t.Helper()
				tt.Frame()
				for _, side := range []editor.DiffSide{editor.DiffOld, editor.DiffNew} {
					x, want := 12, old
					if side == editor.DiffNew {
						want = newColor
						if layout == editor.DiffSplit {
							x = 32
						}
					}
					y := int(2*d.LineTop(side, 0)) + 21
					got := tt.Image().RGBAAt(x, y)
					if got != (color.RGBA{R: want.R, G: want.G, B: want.B, A: want.A}) {
						t.Fatalf("side %d pixel (%d,%d) = %v, want %v", side, x, y, got, want)
					}
				}
			}
			dark := editor.DefaultTheme(window)
			check(dark.Deleted, dark.Added)
			window = ui.LightTheme()
			light := editor.DefaultTheme(window)
			custom := &editor.Theme{Added: ui.Hex("#1848f0")}
			d.Theme = custom
			check(light.Deleted, custom.Added)
			custom.Deleted = ui.Hex("#a420d8")
			check(custom.Deleted, custom.Added)
		})
	}
}

func TestReopenDiffAtBottomWithDifferentViewportHeight(t *testing.T) {
	lines := strings.Split(strings.Repeat("+added line\n", 100), "\n")[:100]
	patch := editor.FilePatch{Hunks: []editor.PatchHunk{{NewStart: 1, NewLines: 100, Lines: lines}}}
	reopen := func(height int, position float64) float64 {
		t.Helper()
		d := &DiffState{DiffState: editor.DiffState{Layout: editor.DiffSplit, Font: ui.Font{Family: "monospace", Size: 13}}, FixedIndicators: true}
		d.SetPatch(patch)
		d.RestoreReading(DiffReadingState{Y: position})
		tt := ui.NewTester(func(c *ui.Context) { DiffView(c, d).Fill() }, 700, height)
		for i := 0; i < 4; i++ {
			tt.Frame()
		}
		return d.SnapshotReading().Y
	}
	bottom := reopen(330, 1e6)
	if bottom <= 52 || reopen(330, bottom) != bottom || reopen(382, bottom) != bottom-52 || reopen(382, 123) != 123 {
		t.Fatal("unexpected reopen range", bottom, reopen(382, bottom), reopen(382, 123))
	}
}
