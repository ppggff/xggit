package app

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestCloseCancelsInactiveWorktreePages(t *testing.T) {
	active := newPage(&gitread.Repo{}, "active", "history")
	hidden := newPage(&gitread.Repo{}, "hidden", "history")
	s := &session{pages: workspacenav.Of(active), workPages: map[string]*page{"a": active, "b": hidden}}
	canceled := 0
	for _, j := range []*cmdexec.Slot{&active.primaryJob, &hidden.detailJob, &hidden.fileJob, &s.moduleJob} {
		j.Busy = true
		j.Cancel = func() { canceled++ }
	}
	s.stop()
	if canceled != 4 {
		t.Fatalf("canceled %d jobs", canceled)
	}
	if active.primaryJob.Seq != 1 || hidden.fileJob.Seq != 1 {
		t.Fatal("pages must be invalidated exactly once")
	}
}
