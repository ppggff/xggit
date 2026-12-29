package detailread

import (
	"testing"
	"xggit/internal/gitread"
)

func TestReadingNameResolution(t *testing.T) {
	moved := gitread.File{Path: "new", OldPath: "old", Status: "R098"}
	other := gitread.File{Path: "old", OldPath: "another", Status: "R090"}
	copied := gitread.File{Path: "copy", OldPath: "old", Status: "C100"}
	for _, tc := range []struct {
		files []gitread.File
		old   bool
		want  string
	}{
		{[]gitread.File{moved, other}, false, "old"},
		{[]gitread.File{other, moved}, true, "new"},
		{[]gitread.File{moved}, false, "new"},
		{[]gitread.File{copied}, false, ""},
	} {
		f, ok := SingleChange(tc.files, "old", tc.old)
		if ok != (tc.want != "") || f.Path != tc.want {
			t.Fatalf("wrong resolution %q %v", f.Path, ok)
		}
	}
}
func TestReadingSourceAndDiffSides(t *testing.T) {
	repo := &gitread.Repo{Head: "head-id"}
	pair := gitread.Comparison{Old: "left", New: "right"}
	moved := gitread.File{Path: "new", OldPath: "old", Status: "R098"}
	for _, tc := range []struct {
		scope              string
		side               int
		diff, source, name string
	}{
		{"", 1, "left", "left", "old"}, {"", 0, "right", "right", "new"},
		{"staged", 1, "HEAD", "head-id", "old"}, {"staged", 0, "INDEX", "INDEX", "new"},
		{"unstaged", 1, "INDEX", "INDEX", "old"}, {"unstaged", 0, "WORKTREE", "WORKTREE", "new"},
	} {
		d, x := DiffSource(pair, moved, tc.scope, tc.side == 1)
		s, y := FileSource(repo, pair, moved, tc.scope, tc.side)
		if d != tc.diff || s != tc.source || x != tc.name || y != tc.name {
			t.Fatalf("%+v: %s %s %s %s", tc, d, x, s, y)
		}
	}
}

func TestSelectMissingAncestorFailsWithoutInstallingPartialDirectory(t *testing.T) {
	q := Selection{File: gitread.File{Path: "sub/file"}, Revision: "invalid",
		Dirs: map[string][]gitread.File{"": {{Path: "sub", Mode: "040000"}}}}
	if _, err := Select(t.Context(), nil, q); err == nil {
		t.Fatal("missing repository accepted")
	}
	if _, err := Select(t.Context(), &gitread.Repo{}, Selection{}); err == nil {
		t.Fatal("missing file accepted")
	}
	result, err := Select(t.Context(), &gitread.Repo{}, q)
	if err == nil || err.Error() != "无效版本" || result.File.Path != "" || len(result.Dirs) != 1 {
		t.Fatal("failed tree unexpectedly installed", result, err)
	}
	result.Dirs["sub"] = []gitread.File{{Path: "sub/other"}}
	if _, ok := q.Dirs["sub"]; ok {
		t.Fatal("failed lookup retained the caller's mutable directory map")
	}
}
