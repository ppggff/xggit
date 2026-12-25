package detailread

import (
	"testing"
	"xggit/internal/gitread"
)

func TestOldRenameIdentity(t *testing.T) {
	r := &gitread.Repo{Head: "head"}
	c := gitread.Comparison{Old: "parent", New: "commit"}
	f := gitread.File{Path: "new.go", OldPath: "old.go", Status: "R100"}
	rev, path := FileSource(r, c, f, "", 1)
	if rev != "parent" || path != "old.go" {
		t.Fatalf("%s %s", rev, path)
	}
	rev, path = FileSource(r, c, f, "unstaged", 1)
	if rev != "INDEX" || path != "old.go" {
		t.Fatalf("%s %s", rev, path)
	}
}

func TestConflictSides(t *testing.T) {
	r := &gitread.Repo{}
	for i, want := range []string{"WORKTREE", "STAGE1", "STAGE2", "STAGE3"} {
		got, _ := FileSource(r, gitread.Comparison{}, gitread.File{Path: "a"}, "conflicts", i)
		if got != want {
			t.Fatalf("%d %s", i, got)
		}
	}
}
