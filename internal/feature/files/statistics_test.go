package files

import (
	"testing"
	"xggit/internal/gitread"
)

func TestLoadedStatsPreserveSelectionAndOwnTheirNumbers(t *testing.T) {
	old := gitread.File{Path: "chosen", Stats: &gitread.LineStats{Added: 2}}
	if v, ok := LoadedStats(old, nil); ok || v.Stats.Added != 2 {
		t.Fatal("missing counts reset")
	}
	v := &gitread.LineStats{Deleted: 3}
	next, ok := LoadedStats(old, v)
	v.Deleted++
	if !ok || next.Stats.Deleted != 3 || old.Stats.Added != 2 || next.Path != old.Path {
		t.Fatal("shared counters or changed path")
	}
}
