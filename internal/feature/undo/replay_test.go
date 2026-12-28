package undo

import (
	"testing"
	"xggit/internal/cmdkernel"
)

func TestPairedPreviewAndMoveUseOneUndoID(t *testing.T) {
	calls := 0
	allocate := func() string { calls++; return "created" }
	preview, slot := OutputID("", "", allocate)
	moved, again := OutputID("", slot, allocate)
	if preview != "created" || preview != moved || again != slot || calls != 1 {
		t.Fatal(preview, moved, again, calls)
	}
	if id, hold := OutputID("original", "held", nil); id != "original" || hold != "held" {
		t.Fatal(id, hold)
	}
	if id, hold := OutputID("", "", allocate); id != "created" || hold != "created" || calls != 2 {
		t.Error("unpaired move", id, hold)
	}
}

func TestUndoRecheckRequiresTheRightPageBeforeAndAfterCreation(t *testing.T) {
	yes, no := func() bool { return true }, func() bool { return false }
	live := func() cmdkernel.Guard {
		return cmdkernel.Guard{Owner: cmdkernel.Owner{PageID: "p", SourceID: "s"}, SourceEpoch: 8, PageIncarnation: 3}
	}
	s := ReplayScope{Creating: true, WatchFocus: true}
	if _, ok := s.Recheck(no, nil, nil, nil); ok {
		t.Error("focus moved")
	}
	if _, ok := s.Recheck(yes, yes, nil, nil); ok {
		t.Error("same ID already claimed")
	}
	if g, ok := s.Recheck(yes, no, live, nil); !ok || g.PageIncarnation != 3 {
		t.Error(g)
	}
	s.Applied = true
	if _, ok := s.Recheck(nil, nil, live, no); ok {
		t.Error("replaced after creation")
	}
	if _, ok := s.Recheck(nil, nil, live, yes); !ok {
		t.Error("same page rejected")
	}
	s = ReplayScope{RepositoryOnly: true}
	if g, ok := s.Recheck(nil, nil, live, nil); !ok || g.PageIncarnation != 0 || g.Owner.PageID != "" || g.SourceEpoch != 8 || g.Owner.SourceID != "s" {
		t.Error(g)
	}
	if _, ok := (ReplayScope{}).Recheck(nil, nil, live, no); ok {
		t.Error("foreign page")
	}
}
