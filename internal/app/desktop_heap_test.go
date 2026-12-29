package app

import (
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/desktopheap"
	"xggit/internal/workspacenav"
)

func TestDesktopHeapOnlyFinalRepositoryCloseArmsReclamation(t *testing.T) {
	a, first, wait := readingFixture(t)
	a.heap = desktopheap.ForRuntime("darwin", false, false)
	other := *first.repo
	other.Path = t.TempDir()
	other.Common = other.Path + "/.git"
	p := newPage(&other, "second", "history")
	a.sessions.Append(&session{repo: &other, pages: workspacenav.Of(p), workPages: map[string]*page{other.Path: p}})
	readRun(t, a, wait, "repo.close", cmdexec.Address{Repository: other.Identity()})
	if !a.heap.Deadline().IsZero() {
		t.Fatal("closing a background repository armed reclamation")
	}
	before := time.Now()
	readRun(t, a, wait, "repo.close", cmdexec.Address{Repository: first.repo.Identity()})
	if a.sessions.Len() != 0 || a.heap.Deadline().Before(before.Add(desktopheap.CloseGrace)) {
		t.Fatal("last repository close did not schedule reclamation")
	}
	// The window can be in the middle of opening a replacement before
	// that session appears in the roster. The request must wait.
	a.heap.LastRepositoryClosed(before.Add(-desktopheap.CloseGrace))
	a.openJob.Busy = true
	a.maintainDesktopHeap()
	if a.heap.Deadline().IsZero() {
		t.Fatal("an in-flight open was ignored")
	}
}
