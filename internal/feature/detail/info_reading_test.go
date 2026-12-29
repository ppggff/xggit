package detail

import (
	"math"
	"testing"
	"xggit/internal/detailui"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

func TestInfoReadingRequiresExactMountAndFinitePose(t *testing.T) {
	p := detailui.Pose{Ready: true, Scene: "s", DocumentID: "doc", Version: 4, X: 26, Y: 7}
	valid := func(p detailui.Pose, doc string) bool {
		return AcceptInfo(p, 4, "s", "doc", func() string { return doc })
	}
	if !valid(p, "doc") || valid(p, "other") {
		t.Fatal("document identity")
	}
	for _, wrong := range []func(*detailui.Pose){
		func(v *detailui.Pose) { v.Ready = false }, func(v *detailui.Pose) { v.Version++ },
		func(v *detailui.Pose) { v.Scene = "other" }, func(v *detailui.Pose) { v.DocumentID = "other" },
		func(v *detailui.Pose) { v.X = float32(math.NaN()) }, func(v *detailui.Pose) { v.Y = -1 },
	} {
		v := p
		wrong(&v)
		if valid(v, "doc") {
			t.Fatal(v)
		}
	}
	if v := (State{}).At(6, 7).InfoReading(); v.X != 6 || v.Y != 7 {
		t.Fatal(v)
	}
}

func TestDetailAvailabilityUsesAppliedPosition(t *testing.T) {
	if c := (Availability{}).Conditions(); c != (Conditions{}) {
		t.Fatal(c)
	}
	target := readtarget.ReadingTarget{Scope: "conflicts", Side: 2}
	facts := (Availability{Kind: pagekind.Working, Target: target, Path: "a", Detail: true, File: true, Module: true}).Conditions()
	if !facts.HasSides || !facts.Working || !facts.HasFile || !facts.Busy || !facts.Notice || !facts.FileBusy {
		t.Fatal(facts)
	}
	if got := AvailableSides(target); len(got) != 4 || got[2] != "ours" {
		t.Fatal(got)
	}
	m, side := 1, 3
	v := PositionOf(target, "a", "rev", "old", 0, true, 17).Page(State{}, &m, &side, 1).WithAvailability(true, true, facts)
	r := v.Reading()
	if ClosedPage().Unavailable == "" || v.Unavailable == "" || !v.Window || v.Conditions != facts || r.Mode != "changes" || r.PendingMode != "tree" || r.Side != "ours" || r.PendingSide != "theirs" || v.Position.Selection != 17 {
		t.Fatal(v)
	}
}
