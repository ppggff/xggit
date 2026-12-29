package files

import (
	"testing"
	"xggit/internal/detailread"
	"xggit/internal/gitread"
)

func TestReadDeliveryDetachesCountsAndRespectsNewSelection(t *testing.T) {
	paths := []gitread.File{{Path: "a", Stats: &gitread.LineStats{Added: 5}}, {Path: "b"}}
	current := gitread.File{Path: "a", Stats: &gitread.LineStats{Added: 2}}
	original := State{}.WithPartial(true)
	merged := original.MergePaths(paths, "a", current, false)
	later := original.MergePaths(paths, "b", gitread.File{Path: "b", Stats: &gitread.LineStats{Added: 11}}, false)
	current.Stats.Added++
	if merged.Partial() || !original.Partial() || paths[0].Stats.Added != 5 || merged.Files()[0].Stats.Added != 2 || later.Files()[0].Stats.Added != 5 {
		t.Fatal("retained wrong counts")
	}
	var d *Directory
	if d.MatchesKey("") || ReadDirectory("empty", gitread.Comparison{}, nil) != nil {
		t.Fatal("missing tree")
	}
	result := &detailread.TreeResult{Full: paths, FullLoaded: true}
	d = ReadDirectory("doc", gitread.Comparison{New: "abc"}, result)
	paths[0].Path = "mutated"
	if !d.MatchesKey("doc") || d.MatchesKey("other") || d.Read().All[0].Path != "a" {
		t.Fatal("wrong directory identity")
	}
	tree := original.LoadedTree(d, true)
	if tree.Directory() != d || !tree.Options().Whole() || tree.FailedRead(true).Directory() != nil || merged.FailedRead(false).Len() != 0 || tree.BeginChanges("issue").Directory() != nil {
		t.Fatal("prior list retained")
	}
}
