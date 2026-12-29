package history

import (
	"testing"
)

func TestMoveDeliveryBindsFocusOnlyToOutstandingWork(t *testing.T) {
	var v Tracker
	if got, ok := (MoveDelivery{Queue: true, Direction: "next"}).Pending(v); !ok || got.Step() != "next" || got.Pending() != "" {
		t.Fatal(got, ok)
	}
	if got, ok := (MoveDelivery{Replace: true, Read: true, ID: "hit"}).Pending(v); !ok || got.Pending() != "hit" || got.Step() != "" {
		t.Fatal(got, ok)
	}
	if got, ok := (MoveDelivery{Replace: true, Reveal: true, ID: "hit"}).Pending(v); ok || got != v {
		t.Fatal(got, ok)
	}
	s := State{}
	if got := s.WithFindHit("hit"); got.Find().Current != "hit" || s.Find().Current != "" {
		t.Fatal(got.Find(), s.Find())
	}
}
