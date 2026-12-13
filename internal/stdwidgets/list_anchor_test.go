package stdwidgets

import (
	"github.com/egoist/mygo/ui"
	"math"
	"testing"
)

func TestListAnchorMeasurementsExpireAfterLayout(t *testing.T) {
	for _, kind := range []string{"list", "table"} {
		t.Run(kind, func(t *testing.T) {
			var anchor ListAnchor
			var state ui.ListState
			count, built := 50000, 0
			hidden := false
			tt := ui.NewTester(func(c *ui.Context) {
				built = 0
				if hidden {
					return
				}
				draw := func(i int) {
					built++
					if kind == "list" {
						anchor.Row(c, i)
					} else {
						anchor.TableRow(c, i)
					}
					ui.Box(c).Height(float32(20 + i%7)).Width(1)
				}
				if kind == "list" {
					list := ui.List(c, &state, count, draw).Fill()
					anchor.Track(c, &state, list)
				} else {
					table := ui.Table(c, &state, []ui.TableColumn{{ID: "item", Title: "Item"}}, count, func(row, col int) { draw(row) }).Fill()
					anchor.TrackTable(c, &state, table)
				}
			}, 300, 183)
			check := func() {
				t.Helper()
				first, last := state.Visible()
				if tt.FramePending() || first > last || anchor.Position().Row != first || anchor.pending {
					t.Fatalf("reading %v, visible %d..%d, pending %t", anchor.Position(), first, last, anchor.pending)
				}
				if len(anchor.rows) != built || built == 0 || built >= count {
					t.Fatalf("kept %d markers for %d rows built this pass", len(anchor.rows), built)
				}
				if got := anchor.rowBounds(first); got != (ui.Rect{}) {
					t.Fatalf("expired row supplied bounds %v", got)
				}
			}
			check()
			tt.Scroll(80, 90, 0, 3.25)
			check()
			if pos := anchor.Position(); pos.Row != 0 || math.Abs(pos.Offset-3.25) > .01 {
				t.Fatalf("fractional scroll %v", pos)
			}
			for i := range 64 {
				tt.Scroll(80, 90, 0, 253.5)
				check()
				if i == 32 {
					tt.SetSize(340, 251)
					tt.SetZoom(1.25)
				}
			}
			hidden = true
			tt.Frame()
			hidden = false
			pos := ListPosition{Row: 42, Offset: 5.25}
			anchor.Restore(&state, pos)
			tt.Frame()
			check()
			if got := anchor.Position(); got.Row != pos.Row || math.Abs(got.Offset-pos.Offset) > .05 {
				t.Fatalf("restored %v, want %v", got, pos)
			}
			count = 0
			tt.Frame()
			if first, last := state.Visible(); last >= first {
				t.Fatalf("empty list shows %d..%d", first, last)
			}
			count = 4000
			state.FollowEnd = true
			anchor.Restore(&state, ListPosition{Following: true})
			tt.Frame()
			count += 11
			tt.Frame()
			check()
			if !anchor.Position().Following || !state.AtEnd() {
				t.Fatalf("lost end after append %v", anchor.Position())
			}
		})
	}
}
