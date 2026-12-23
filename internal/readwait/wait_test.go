package readwait

import "testing"

func TestWaitFollowsOnlyItsOwnRead(t *testing.T) {
	var w Wait
	if w.Pending() || w.Owns(0) || w.Reading(0) {
		t.Fatal("an idle wait owns a read that never started", w)
	}
	w.Begin(1)
	w.Stop(1)
	if w.Phase() != Stopped || w.Reading(1) || !w.Owns(1) {
		t.Fatal("a stopped read lost its late receipt", w)
	}
	w.Begin(2)
	w.Stop(1)
	if w.Drop(1) || !w.Reading(2) || w.Owns(1) {
		t.Fatal("an old read ended the current one", w)
	}
	if !w.Drop(2) || w.Pending() || !w.Owns(2) || w.Drop(2) {
		t.Fatal("a dropped read still waits or lost its late receipt", w)
	}
	w.Begin(3)
	w.Park()
	if w.Phase() != Parked || w.Owns(3) || w.Drop(3) {
		t.Fatal("a parked target still accepts an earlier read", w)
	}
	w.Clear()
	if w != (Wait{}) {
		t.Fatal("a cleared wait kept something", w)
	}
}
