package files

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/workspacesnapshot"
)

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
