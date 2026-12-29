package pages

import (
	"testing"
	"xggit/internal/gitread"
)

func TestPendingDetailKeepsRequestPointerAndRestoredFile(t *testing.T) {
	a, b := 1, 1
	v := PendingDetail[int]{}.Park(DetailTarget[int]{Selected: true, Path: "old", Reading: &b})
	side := v.Transition(false, "new", &a, &b).Next()
	mode := v.Transition(true, "new", &a, &b).Next()
	if !side.Selected || side.Side != &b || side.Mode != nil || side.Path != "old" || side.Reading != nil || side.ModeFor(5) != 5 {
		t.Fatal(side)
	}
	if mode.Mode != &a || mode.Side != nil || mode.Path != "new" || mode.ModeFor(5) != 1 || v.Next().Reading != &b {
		t.Fatal(mode)
	}
	q := gitread.Comparison{New: "rev"}
	s := State{}.WithComparison(q).WithMode(1).WithSide(2).WithScope("x")
	if !s.RestoresFile("a", "a", q, 1, 2, "x") || s.RestoresFile("a", "a", q, 1, 1, "x") || s.RestoresFile("a", "b", q, 1, 2, "x") || s.RestoresFile("a", "a", q, 1, 2, "y") {
		t.Fatal("wrong file revealed")
	}
}

func TestPendingDetailFailureAndShallowBoundary(t *testing.T) {
	side, pos := 1, 23
	pending := PendingDetail[int]{}.Park(DetailTarget[int]{Selected: true, Side: &side, Reading: &pos, Path: "a"})
	if v := pending.FailedRequest(true, false).Next(); v.Selected || v.Side != nil || v.Reading != &pos {
		t.Fatal(v)
	}
	if v := pending.FailedRequest(false, true).Next(); v != (DetailTarget[int]{}) {
		t.Fatal(v)
	}
	if v := pending.FailedRequest(false, false).Next(); v.Selected || v.Path != "a" || v.Reading != &pos {
		t.Fatal(v)
	}
	if v := pending.ReceivedDetail(true, true, false).Next(); v.Path != "a" || v.Reading != &pos {
		t.Fatal(v)
	}
	if v := pending.ReceivedDetail(true, false, true).Next(); v.Path != "" || v.Reading != &pos {
		t.Fatal(v)
	}
	if v := pending.ReceivedDetail(true, false, false).Next(); v.Reading != nil {
		t.Fatal(v)
	}
}
