package stdwidgets

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Compare the same viewport in a fresh window and one that has scrolled
// through 60,000 rows. Extra registrations on retired rows affect every frame.
func BenchmarkListAnchorFrame(b *testing.B) {
	for _, tc := range []struct {
		name  string
		steps int
	}{{"initial", 0}, {"after-60000", 6000}} {
		b.Run(tc.name, func(b *testing.B) {
			var anchor ListAnchor
			var state ui.ListState
			tt := ui.NewTester(func(c *ui.Context) {
				list := ui.List(c, &state, 100_000, func(row int) {
					anchor.Row(c, row)
					ui.Box(c).Height(22).Width(1)
				}).Fill()
				anchor.Track(c, &state, list)
			}, 168, 143)
			for range tc.steps {
				tt.Scroll(80, 70, 0, 220)
			}
			if anchor.Position().Row != tc.steps*10 {
				b.Fatal("incomplete scroll", anchor.Position())
			}
			// Match the row, overscan and pointer state for both measurements.
			anchor.Restore(&state, ListPosition{Row: 10})
			tt.Frame()
			tt.Scroll(80, 70, 0, 220)
			for range 12 {
				tt.Frame()
			}
			before := anchor.Position()
			if before.Row != 20 || tt.FramePending() {
				b.Fatal("unexpected viewport", before)
			}
			b.ReportAllocs()
			for b.Loop() {
				tt.Frame()
			}
			if anchor.Position() != before || tt.FramePending() {
				b.Fatal("repainting moved the list")
			}
		})
	}
}
