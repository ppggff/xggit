package pages

import (
	"testing"
	"xggit/internal/pagekind"
	"xggit/internal/readwait"
)

func TestPrimaryFailureRetainsOnlySavedReadings(t *testing.T) {
	var p Primary[string]
	var busy bool
	p, busy = p.Start("saved", 7, false, true)
	if busy || p.Next() != "saved" || p.Reading(7) || !p.Owns(7) || !p.Pending() {
		t.Fatal(p)
	}
	p, busy = p.Start("new", 8, true, false)
	if !busy || !p.Reading(8) {
		t.Fatal(p)
	}
	p = p.Finish(7, false)
	if !p.Reading(8) || p.Next() != "new" {
		t.Fatal("late finalizer", p)
	}
	p = p.Finish(8, false)
	if p.Next() != "" || p.Pending() || !p.Owns(8) {
		t.Fatal(p)
	}
	p, isBlame := p.ResetForRestore(pagekind.History)
	_, other := p.ResetForRestore(pagekind.Blame)
	if isBlame || p.Owns(8) || !other {
		t.Fatal(p)
	}
	saved := "saved"
	if PendingSnapshot(true, &saved, nil, nil) != &saved || PendingSnapshot[string](false, nil, func() bool { return false }, nil) != nil {
		t.Fatal("wrong pending record")
	}
	if got := PendingSnapshot(false, &saved, func() bool { return true }, func() string { return "blame" }); got == nil || *got != "blame" {
		t.Fatal(got)
	}
}
func TestPendingDetailRetargetsWithoutLosingTheSavedFile(t *testing.T) {
	var d PendingDetail[string]
	view := "old"
	d = d.ReopenAt("file", &view)
	if d.Next().Reading != &view || !d.PlacePending() || d.Phase() != readwait.Parked {
		t.Fatal(d)
	}
	d = d.Begin(d.Next(), 1)
	d = d.SettleFile()
	if !d.Reading(1) || !d.PlacePending() {
		t.Fatal(d)
	}
	d = d.Stop(1)
	d = d.SettleFile()
	if d.PlacePending() || d.Pending() || d.Next().Reading != &view {
		t.Fatal(d)
	}
	d = d.KeepPath("new")
	d = d.Retarget(false)
	if d.Pending() || d.Next().Path != "new" || d.Next().Reading != &view {
		t.Fatal(d)
	}
	d = d.Retarget(true)
	if !d.Next().Selected || !d.PlacePending() {
		t.Fatal(d)
	}
	side, mode := 1, 0
	d = d.Begin(DetailTarget[string]{Side: &side, Mode: &mode, Path: "draft"}, 2)
	d = d.KeepReading(&view)
	d = d.ChangeSelection()
	if !d.Next().Selected || d.Next().Mode != nil || d.Next().Side != &side || d.Next().Reading != &view || !d.Reading(2) {
		t.Fatal(d)
	}
	d = d.ClearSide()
	d = d.ExpectSelection(false)
	d = d.DropReading()
	if d.Next().Side != nil || d.Next().Reading != nil || d.Next().Selected || d.Next().Path != "draft" {
		t.Fatal(d)
	}
	d = d.DropMode()
	if d.Phase() != readwait.Parked || d.Owns(2) || d.Next().Path != "" {
		t.Fatal(d)
	}
}

func TestPendingTransitionsDoNotMutateEarlierCaptures(t *testing.T) {
	var primary Primary[string]
	active := primary.Begin("first", 1)
	replacement := active.Park("second")
	if !active.Reading(1) || active.Next() != "first" || replacement.Owns(1) || primary.Pending() {
		t.Fatal(primary, active, replacement)
	}
	var detail PendingDetail[int]
	place := 5
	old := detail.ReopenAt("first", &place)
	next := old.ChangeSelection().KeepPath("second").DropReading()
	if old.Next().Selected || old.Next().Path != "first" || old.Next().Reading != &place || !next.Next().Selected || next.Next().Path != "second" || next.Next().Reading != nil {
		t.Fatal(old, next)
	}
}
