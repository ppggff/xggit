package pages

import (
	"testing"
)

func TestUnpublishedFileOnlyDropsItsOwnDetachedReading(t *testing.T) {
	type reading struct{ History, File int }
	old := &reading{History: 4, File: 7}
	clear := func(p *reading) { p.File = 0 }
	v := ReaderMode{CurrentPath: "p", SourceRev: "r", Preview: 1, Mode: 2, OnlyFile: true}
	var d PendingDetail[int]
	if mode, pose := FileCheckpoint(d, v, old, func() bool { return true }, nil); mode != v || pose != old {
		t.Fatal("changed published reading")
	}
	for _, selected := range []bool{false, true} {
		mode, pose := FileCheckpoint(d.ExpectSelection(selected), v, old, func() bool {
			if selected {
				t.Fatal("selected already")
			}
			return false
		}, clear)
		if mode != (ReaderMode{Mode: 2, OnlyFile: true}) || pose == nil || pose == old || pose.History != 4 || pose.File != 0 || old.File != 7 {
			t.Error(mode, pose, old)
		}
	}
	if mode, pose := FileCheckpoint(d.ExpectSelection(true), v, (*reading)(nil), nil, clear); pose != nil || mode.CurrentPath != "" {
		t.Error("invented reading")
	}
}
