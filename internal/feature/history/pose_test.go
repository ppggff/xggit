package history

import (
	"math"
	"testing"
	"xggit/internal/historyview"
	"xggit/internal/stdwidgets"
)

func TestHistoryPoseAcceptsOnlyOriginalPrimitiveVersions(t *testing.T) {
	versions := ReadingVersions{List: 3, Graph: 4, Conditions: 5}
	r := historyview.Reading{Version: 3, GraphVersion: 4, ConditionVersion: 5, GraphX: 20, ConditionX: 21, ConditionY: 22, RevealSerial: 6, Position: stdwidgets.ListPosition{Row: 2, Offset: 8}}
	s := linear().WithRow(1).Adding(mid)
	view := versions.Accept(r, r, 3, false, 800, 6, 6)
	if !view.List || !view.Graph || !view.Viewport || !view.Conditions || !view.Reveal {
		t.Fatal(view)
	}
	if got := versions.Accept(r, r, 3, true, 800, 6, 6); got != (AcceptedReading{Reveal: true}) {
		t.Fatal(got)
	}
	next := s.WithFinalPose(r, versions)
	if next.Position() != r.Position || next.GraphX() != 20 || next.ConditionX() != 21 || next.ConditionY() != 22 || next.Row() != 1 || !next.Selected().Has(mid) {
		t.Fatal("release crossed a business boundary")
	}
	if kept := s.WithFinalPose(r, ReadingVersions{}); kept.Position() != s.Position() || kept.GraphX() != s.GraphX() || kept.ConditionY() != s.ConditionY() {
		t.Fatal("mixed versions")
	}
	bad := r
	bad.Position.Offset = -1
	bad.GraphX = float32(math.Inf(1))
	bad.ConditionX = float32(math.NaN())
	if got := versions.Accept(r, bad, 3, false, -1, 7, 6); got != (AcceptedReading{}) {
		t.Fatal(got)
	}
	if RestorePosition(stdwidgets.ListPosition{Row: -1, Offset: math.NaN()}) != (stdwidgets.ListPosition{}) {
		t.Fatal("restored invalid position")
	}
	if _, ok := s.VisitedRow(); !ok || VisitCursor("", tip) != tip || VisitCursor(mid, tip) != mid || s.ReadingRowsToken(4) == s.ReadingRowsToken(5) {
		t.Fatal("original row")
	}
}
