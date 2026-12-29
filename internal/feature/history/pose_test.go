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

func TestLiveHistoryPoseValidatesFrameBeforeCheckingIndividualVersions(t *testing.T) {
	s := linear().WithRow(1).Adding(mid)
	current := ReadingFrame{Projection: "p", Instance: 5, FindReveal: 3, RevealSerial: 3, Versions: ReadingVersions{List: 3, Graph: 4, Conditions: 5}}
	reading := historyview.Reading{Rows: s.ReadingRowsToken(5), Version: 3, GraphVersion: 4, ConditionVersion: 5, GraphX: 12, ConditionX: 4, ConditionY: 8, RevealSerial: 3, Position: stdwidgets.ListPosition{Row: 1, Offset: 10}}
	v := historyview.Values{Projection: "p", Reading: reading}
	snapshot := func(rows int) historyview.Snapshot {
		return historyview.New(v, make([]historyview.Row, rows), historyview.Style{}, nil, nil)
	}
	model := snapshot(3)
	accept := func() AcceptedReading { return s.AcceptFrame(model, current, reading, 640, nil) }
	ok := accept()
	next := s.WithLivePose(reading, ok)
	if !ok.Reveal || !ok.Viewport || next.Position() != reading.Position || next.GraphX() != 12 || next.ConditionX() != 4 || next.ConditionY() != 8 || next.Row() != s.Row() || !next.Selected().Has(mid) {
		t.Fatal(ok, next.Position())
	}
	current.Projection = "other"
	if accept() != (AcceptedReading{}) {
		t.Fatal("replaced projection")
	}
	current.Projection = "p"
	current.Instance++
	if accept() != (AcceptedReading{}) {
		t.Fatal("replaced page")
	}
	current.Instance--
	reading.Rows = "other"
	if accept() != (AcceptedReading{}) {
		t.Fatal("different report rows")
	}
	v.ComparisonView = "comparison"
	v.Reading.Rows = reading.Rows
	model = snapshot(3)
	if got := accept(); got != (AcceptedReading{Reveal: true}) {
		t.Fatal(got)
	}
	if kept := s.WithLivePose(reading, accept()); kept.Position() != s.Position() || kept.GraphX() != s.GraphX() || kept.ConditionX() != s.ConditionX() {
		t.Fatal("comparison installed history scroll")
	}
	reading.Rows = s.ReadingRowsToken(5)
	v.ComparisonView = ""
	v.Reading = reading
	model = snapshot(0)
	if got := s.AcceptFrame(model, current, reading, 640, func() bool { return true }); got != (AcceptedReading{}) {
		t.Fatal("unfinished empty page", got)
	}
	if got := s.AcceptFrame(model, current, reading, 640, func() bool { return false }); got.List || !got.Graph || !got.Conditions {
		t.Fatal("unrelated pose lost", got)
	}
	model = snapshot(3)
	reading.GraphVersion++
	if kept := s.WithLivePose(reading, accept()); kept.Position() != reading.Position || kept.GraphX() != s.GraphX() || kept.ConditionX() != 4 {
		t.Fatal("mixed reading versions")
	}
}
