package app

import (
	"fmt"
	"strings"
	"testing"
	"xggit/internal/colors"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Alignment fillers must show faint diagonal hatching, not a stack of
// overlapping horizontal lines at the top of the missing side.
func TestSplitDiffFillerDoesNotBecomeHorizontalRule(t *testing.T) {
	for _, added := range []bool{true, false} {
		for _, lines := range []int{2, 13} {
			t.Run(fmt.Sprintf("added=%v/lines=%d", added, lines), func(t *testing.T) {
				old, nw := "before\nafter\n", "before\n"+strings.Repeat("inserted\n", lines)+"after\n"
				paneStart := 0
				if !added {
					old, nw = nw, old
					paneStart = 300
				}
				d := &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer(old), New: editor.NewBuffer(nw), ExpandUnchanged: true}}
				d.Indicators = editor.DiffClassic
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetTheme(colors.Theme("gitweb"))
					d.Theme = colors.New("gitweb", nil).Code(c.Theme())
					stdreader.DiffView(c, d).Fill()
				}, 600, 400)
				img := tt.Image()
				maxInk := 0
				inkRows := 0
				for y := 18; y < min(330, 18+lines*20); y++ {
					ink := 0
					for x := paneStart + 130; x < paneStart+280; x++ {
						px := img.RGBAAt(x, y)
						if px.R < 250 && px.G < 250 && px.B < 250 {
							ink++
						}
					}
					maxInk = max(maxInk, ink)
					if ink > 0 {
						inkRows++
					}
				}
				if maxInk > 120 {
					t.Fatalf("filler collapsed into a horizontal rule: %d of 150 pixels", maxInk)
				}
				if inkRows < 10 {
					t.Fatalf("missing diagonal filler: only %d rows contain ink", inkRows)
				}
			})
		}
	}
}
