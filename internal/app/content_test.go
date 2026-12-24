package app

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestOldRenameIdentity(t *testing.T) {
	r := &gitread.Repo{Head: "head"}
	c := gitread.Comparison{Old: "parent", New: "commit"}
	f := gitread.File{Path: "new.go", OldPath: "old.go", Status: "R100"}
	rev, path := fileSource(r, c, f, "", 1)
	if rev != "parent" || path != "old.go" {
		t.Fatalf("%s %s", rev, path)
	}
	rev, path = fileSource(r, c, f, "unstaged", 1)
	if rev != "INDEX" || path != "old.go" {
		t.Fatalf("%s %s", rev, path)
	}
}
func TestConflictSides(t *testing.T) {
	r := &gitread.Repo{}
	for i, want := range []string{"WORKTREE", "STAGE1", "STAGE2", "STAGE3"} {
		got, _ := fileSource(r, gitread.Comparison{}, gitread.File{Path: "a"}, "conflicts", i)
		if got != want {
			t.Fatalf("%d %s", i, got)
		}
	}
}
func TestUnknownEncoding(t *testing.T) {
	if readableText([]byte{0xff}) || readableText([]byte{'a', 0}) {
		t.Fatal("binary rendered as text")
	}
	if !readableText([]byte("中文\r\n")) {
		t.Fatal("valid UTF8 rejected")
	}
}

func TestCloseCancelsInactiveWorktreePages(t *testing.T) {
	active := newPage(&gitread.Repo{}, "active", "history")
	hidden := newPage(&gitread.Repo{}, "hidden", "history")
	s := &session{pages: workspacenav.Of(active), workPages: map[string]*page{"a": active, "b": hidden}}
	canceled := 0
	for _, j := range []*cmdexec.Slot{&active.historyJob, &hidden.detailJob, &hidden.fileJob, &s.moduleJob} {
		j.Busy = true
		j.Cancel = func() { canceled++ }
	}
	s.stop()
	if canceled != 4 {
		t.Fatalf("canceled %d jobs", canceled)
	}
	if active.historyJob.Seq != 1 || hidden.fileJob.Seq != 1 {
		t.Fatal("pages must be invalidated exactly once")
	}
}
