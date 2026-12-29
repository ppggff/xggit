package app

import (
	"strconv"
	"testing"
)

// Measure just the handoff to the previous display, with a live selection
// and no concurrent Git work. Both a single click and a large range matter.
func BenchmarkRetainDetailSelection(b *testing.B) {
	for _, n := range []int{1, 16, 1000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			a := navFixture()
			p := a.current().current()
			ids := make([]string, n)
			for i := range ids {
				ids[i] = strconv.Itoa(i)
			}
			p.timeline = p.timeline.Selecting(ids)
			rememberDetail(p)
			shown := p.detail.shown
			if shown == nil || shown.timeline.Selected().Len() != n || shown.timeline.Selected().Revision() != uint64(n) {
				b.Fatal("incomplete detail")
			}
			b.ReportAllocs()
			for b.Loop() {
				rememberDetail(p)
			}
		})
	}
}
