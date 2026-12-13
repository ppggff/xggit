package stdreader

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func oneSidedPatch(addition bool) editor.FilePatch {
	h := editor.PatchHunk{}
	for i := range 98 {
		line := fmt.Sprintf("body of long line %d with argument %s", i, strings.Repeat("ab", 21))
		if addition {
			h.NewStart = 1
			h.NewLines++
			h.Lines = append(h.Lines, "+"+line)
		} else {
			h.OldStart = 1
			h.OldLines++
			h.Lines = append(h.Lines, "-"+line)
		}
	}
	return editor.FilePatch{Hunks: []editor.PatchHunk{h}}
}

// Check the first live paint against the settled, fully painted editor.
// The preflight may limit pixels, but the visible controls must not move.
func TestDiffFirstPaintKeepsVisibleHeaderGeometry(t *testing.T) {
	type row struct {
		title  string
		bounds ui.Rect
	}
	multi, headers := patchFixture(400, 40)
	for _, p := range []editor.FilePatch{oneSidedPatch(true), oneSidedPatch(false), multi} {
		h := p.Hunks
		if p.Hunks[0].NewLines != 0 && p.Hunks[0].OldLines != 0 {
			h = headers
		}
		template, err := PreparePatch(p, true, h, "a.go", "b.go")
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			layout         editor.DiffLayout
			percent, scale float32
			wrap           bool
		}{
			{editor.DiffSplit, 0, 1, false},
			{editor.DiffSplit, 50, 2, false},
			{editor.DiffSplit, 30, 1.25, false},
			{editor.DiffUnified, 0, 2, false},
			{editor.DiffSplit, 50, 2, true},
		} {
			const width, height = 873, 505
			var paints [][]row
			var d *DiffState
			w := ui.NewRecorder(func(c *ui.Context) {
				var rows []row
				d.RenderSeparator = func(_ *ui.Context, box ui.Element, sep *DiffSeparator) {
					box.Draw(func(_ *ui.Painter, r ui.Rect) { rows = append(rows, row{sep.Header, r}) })
				}
				DiffView(c, d).Size(width, height)
				c.Root().DrawOver(func(*ui.Painter, ui.Rect) { paints = append(paints, rows) })
			}, ui.RecorderOptions{Width: int(width * tc.scale), Height: int(height * tc.scale), Scale: tc.scale})
			for _, y := range []float64{0, 95} {
				d = template.Mount()
				d.Layout, d.Wrap = tc.layout, tc.wrap
				d.SetSplitWidthPercent(tc.percent)
				d.Font = ui.Font{Family: "monospace", Size: 12}
				d.DynamicHunks, d.FixedIndicators = true, true
				d.ViewportScale, d.Viewport = tc.scale, ui.Rect{W: width, H: height}
				d.RestoreReading(DiffReadingState{Y: y, OldActive: true})
				paints = nil
				w.Frame(0)
				w.Frame(0)
				if len(paints) < 2 || y == 0 && len(paints[0]) == 0 || !slices.Equal(paints[0], paints[len(paints)-1]) {
					t.Fatalf("settings=%+v y=%v headers moved: %v", tc, y, paints)
				}
				for _, r := range paints[0] {
					if r.bounds.W < width/2 {
						t.Fatal("visible separator clipped by measurement", r)
					}
				}
			}
			w.Close()
		}
	}
}

func BenchmarkOneSidedDiffFirstPaint(b *testing.B) {
	for _, addition := range []bool{true, false} {
		patch := oneSidedPatch(addition)
		template, err := PreparePatch(patch, true, patch.Hunks, "a.go", "b.go")
		if err != nil {
			b.Fatal(err)
		}
		b.Run(fmt.Sprintf("added=%t", addition), func(b *testing.B) {
			var d *DiffState
			window := ui.NewRecorder(func(c *ui.Context) { DiffView(c, d).Fill() }, ui.RecorderOptions{Width: 1746, Height: 1010, Scale: 2})
			defer window.Close()
			b.ReportAllocs()
			for b.Loop() {
				d = template.Mount()
				d.Font = ui.Font{Family: "monospace", Size: 12}
				d.DynamicHunks, d.FixedIndicators = true, true
				d.ViewportScale = 2
				d.Viewport = ui.Rect{W: 873, H: 505}
				d.RenderSeparator = func(_ *ui.Context, _ ui.Element, _ *DiffSeparator) {}
				window.Frame(0)
			}
		})
	}
}
