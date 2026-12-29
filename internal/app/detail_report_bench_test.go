package app

import (
	"strconv"
	"testing"

	"xggit/internal/detailui"
	"xggit/internal/detailview"

	"github.com/egoist/mygo/ui"
)

// A no-action report still validates the original frame. Its cost
// should be independent of the length of the formatted message.
func BenchmarkDetailReport(b *testing.B) {
	for _, n := range []int{0, 32, 1000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			a := navFixture()
			s := a.current()
			p := s.current()
			f := detailFrame{owner: s, page: p, display: p, guard: a.historyOwnerGuard(s, p), scene: a.detailScene(s, p), token: a.detailFrameToken(s, p)}
			v := detailview.Values{Scene: f.scene, Token: f.token, OID: s.repo.Head, InfoOpen: true}
			v.CommitInfo.Message = make([]ui.Span, n)
			f.model = detailview.New(v, nil, nil, nil, nil, nil)
			report := detailui.Report{Scene: f.scene, Token: f.token}
			b.ReportAllocs()
			for b.Loop() {
				if err := a.consumeDetailReport(f, report); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
