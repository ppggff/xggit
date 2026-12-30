package files

import (
	"slices"
	"testing"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/workspacesnapshot"
)

func TestVisitRebindsFoldersWithoutTakingAnotherPagesOptions(t *testing.T) {
	c := gitread.Comparison{New: "commit"}
	visit := Saved{OpenDirs: []string{"lib"}, FileFilter: "old", TreeCollapsed: true,
		OtherFilesMode: &workspacesnapshot.AppFilesModeReading{Mode: 1, Path: "lib/item"}}
	opts := filelist.OrderChange(filelist.Order{Sort: "name-desc", FoldersFirst: true}).Apply(filelist.Options{}.WithWhole(true).WithFilter("new"))
	page := State{}.WithOptions(opts).Opening("src")
	frozen := page.Save().AtVisit(visit.Visit())
	initial := State{}.RestoredForPage(frozen, 0, c)
	next := initial.RebindTree(visit.Visit(), 0, c)
	if initial.Token(1) == next.Token(1) || next.Options() != opts || next.Opened("src") || !next.Opened("lib") || !next.Save().TreeCollapsed {
		t.Fatal("tree kept the provisional binding or changed the page choices", next.Save())
	}
	visit.OpenDirs[0] = "modified"
	visit.OtherFilesMode.Path = "other"
	if !slices.Equal(next.KeptOpen(), []string{"lib"}) || next.Left(1, c).Path != "lib/item" || !page.Opened("src") {
		t.Fatal("a restored tree shared mutable storage")
	}
}

func TestCheckpointIncludesOnlyOtherMode(t *testing.T) {
	c := gitread.Comparison{Scope: "fixture"}
	other := &workspacesnapshot.AppFilesModeReading{Mode: 1, Path: "kept"}
	s := State{}.WithLeft(c, other)
	saved := s.SaveForPage(0, c)
	if saved.OtherFilesMode == nil || saved.OtherFilesMode.Path != "kept" || s.SaveForPage(1, c).OtherFilesMode != nil {
		t.Fatal(saved)
	}
	if next := s.RestoredForPage(saved, 1, c); next.Left(1, c) != nil || saved.OtherFilesMode == nil {
		t.Fatal("wrong mode restored")
	}
	if next := s.RestoredForPage(saved, 0, c); next.Left(1, c) == nil {
		t.Fatal("other mode missing")
	}
}
