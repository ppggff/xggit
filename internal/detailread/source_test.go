package detailread

import (
	"context"
	"errors"
	"reflect"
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

// Cancel at the return check after a cache hit, without a scheduler race or
// a live repository. No partial directory result may escape on cancellation.
type cancelAfterTreeAdmission struct {
	context.Context
	cancel context.CancelFunc
}

func (c *cancelAfterTreeAdmission) Err() error {
	err := c.Context.Err()
	c.cancel()
	return err
}
func TestCanceledTreeCannotPublishCachedPathAndStatistics(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	file := gitread.File{Path: "cached"}
	query := TreeRequest{
		Revision: "head", Path: file.Path,
		Dirs:  map[string][]gitread.File{"": {file}},
		Whole: true, FullLoaded: true, Full: []gitread.File{file},
		Comparison: &gitread.Comparison{}, CachedChanges: map[string]gitread.File{file.Path: file},
	}
	repo := &gitread.Repo{Head: "head"}
	ok, err := Tree(t.Context(), repo, query)
	if err != nil || ok.Chosen.Path != file.Path || len(ok.Changes) != 1 || !ok.FullLoaded {
		t.Fatal("fixture missed cache", ok, err)
	}
	got, err := Tree(&cancelAfterTreeAdmission{ctx, stop}, repo, query)
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(got, TreeResult{}) {
		t.Fatal("canceled read returned partial state", got, err)
	}
}
