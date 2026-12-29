package app

import (
	"strconv"
	"testing"

	"xggit/internal/historyui"
	"xggit/internal/historyview"
	"xggit/internal/stdwidgets"
)

// Scrolling changes placement. The size of the reference menu and of
// the selected set should have no effect on accepting one frame report.
func BenchmarkHistoryComponentReading(b *testing.B) {
	for _, n := range []int{0, 32, 1000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			a := navFixture()
			s := a.current()
			p := s.current()
			projection := historyProjectionToken(p)
			scene := a.historyScene(s, p)
			reading := historyview.Reading{Rows: p.timeline.ReadingRowsToken(p.commandInstance), Version: p.historyReadingVersion, GraphVersion: p.historyGraphReadingVersion, ConditionVersion: p.historyConditionReadingVersion}
			v := historyview.Values{Scene: scene, Projection: projection, Reading: reading}
			for i := 0; i < n; i++ {
				key := strconv.Itoa(i)
				v.ScopeMenu = append(v.ScopeMenu, historyview.MenuItem{Key: key, Label: key})
				v.Selected = append(v.Selected, key)
			}
			model := historyview.New(v, []historyview.Row{{OID: s.repo.Head}}, historyview.Style{}, nil, nil)
			frame := historyFrame{owner: s, page: p, epoch: s.commandEpoch, instance: p.commandInstance, run: a.commandRun(), scene: scene, model: model}
			report := historyui.Report{Scene: scene, Reading: reading, GraphViewport: 700}
			report.Reading.Position.Offset = 4
			if err := a.installHistoryComponentReading(frame, report); err != nil || p.timeline.Position().Offset != 4 {
				b.Fatal(err, p.timeline.Position())
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				report.Reading.Position.Offset = float64(i % 16)
				if err := a.installHistoryComponentReading(frame, report); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkAvatarViewportRow(b *testing.B) {
	p := navFixture().current().current()
	p.restoreHistoryPosition(stdwidgets.ListPosition{Row: 12, Offset: 4})
	b.ReportAllocs()
	for b.Loop() {
		if p.historyViewportPosition().Row != 12 {
			b.Fatal("different anchor")
		}
	}
}
