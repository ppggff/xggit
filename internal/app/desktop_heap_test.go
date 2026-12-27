package app

import (
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

func TestDesktopHeapRespectsExplicitRuntimeSettings(t *testing.T) {
	for _, key := range []string{"GOGC", "GOMEMLIMIT"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, map[string]string{"GOGC": "off", "GOMEMLIMIT": "220MiB"}[key])
			h := newDesktopHeap()
			h.lastRepositoryClosed()
			if h.enabled || !h.reclaimAfter.IsZero() {
				t.Fatal("explicit environment must disable automatic tuning and reclamation")
			}
			if percent, release := h.plan(time.Now(), true, false, highLiveHeap, reclaimHeap); percent != 0 || release {
				t.Fatal("overrode runtime settings")
			}
		})
	}
}

// An open workspace can retain about 120 MiB before the first branch
// switch. Use the last live set even if temporary objects fill a much
// larger heap. Small variations during paging should not change the pacer.
func TestDesktopHeapOpenWorkspacePacing(t *testing.T) {
	h := desktopHeap{enabled: true}
	for _, sample := range []struct {
		liveMiB uint64
		change  int
	}{
		{59, 0}, {94, 75}, {95, 0}, {96, 45}, {121, 0}, {139, 0},
		{95, 0}, {81, 0}, {80, 75}, {94, 0}, {48, 100},
	} {
		percent, release := h.plan(time.Now(), true, false, sample.liveMiB<<20, 280<<20)
		if percent != sample.change || release {
			t.Fatalf("live %d MiB: change %d, release %t, want %d and no release", sample.liveMiB, percent, release, sample.change)
		}
	}
}

// Empty windows can keep the last repository until another allocation
// starts a collection. Use representative committed heaps after closure.
func TestDesktopHeapIdleCloseUsesCurrentHeap(t *testing.T) {
	const mib = 1 << 20
	for _, tc := range []struct {
		name       string
		live, heap uint64
		want       bool
	}{
		{"small", 13, 23, false},
		{"just below", 18, 31, false},
		{"at threshold", 18, 32, true},
		{"medium history", 24, 37, true},
		{"large history", 46, 61, true},
		{"after tab cleanup", 63, 121, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := desktopHeap{enabled: true, growth: highHeapGC}
			h.lastRepositoryClosed()
			due := h.reclaimAfter
			if percent, release := h.plan(due, false, true, highLiveHeap, 256*mib); percent != defaultGC || release || h.reclaimAfter.IsZero() {
				t.Fatal("busy close must reset growth and defer the collection")
			}
			_, release := h.plan(due.Add(time.Second), false, false, tc.live*mib, tc.heap*mib)
			if release != tc.want || !h.reclaimAfter.IsZero() {
				t.Fatalf("live=%d MiB, committed=%d MiB, release=%t, want %t", tc.live, tc.heap, release, tc.want)
			}
			if _, again := h.plan(due.Add(time.Minute), false, false, highLiveHeap, 256*mib); again {
				t.Fatal("idle window collected twice for one close")
			}
		})
	}
}

func TestDesktopHeapTracksLiveWorkingSet(t *testing.T) {
	h := desktopHeap{enabled: true}
	for _, tc := range []struct {
		live uint64
		want int
	}{
		{largeLiveHeap - 1, 0}, {largeLiveHeap, largeHeapGC}, {highLiveHeap - 1, 0},
		{highLiveHeap, highHeapGC}, {highLiveHeap + 1, 0}, {midLiveHeap + 1, 0},
		{midLiveHeap, largeHeapGC}, {midLiveHeap + 1, 0},
		{smallLiveHeap + 1, 0}, {smallLiveHeap, defaultGC}, {smallLiveHeap - 1, 0},
		{highLiveHeap, highHeapGC}, {smallLiveHeap, defaultGC},
		{largeLiveHeap - 1, 0}, {highLiveHeap, highHeapGC},
	} {
		if percent, release := h.plan(time.Now(), true, false, tc.live, 4*reclaimHeap); percent != tc.want || release {
			t.Fatalf("live %d: change %d, reclaim %t, want change %d only", tc.live, percent, release, tc.want)
		}
	}
	// An empty window without a close request must never force a collection.
	if percent, release := h.plan(time.Now(), false, false, highLiveHeap, reclaimHeap); percent != defaultGC || release {
		t.Fatal("empty window did not return to normal pacing")
	}
	if percent, release := h.plan(time.Now(), false, false, highLiveHeap, reclaimHeap); percent != 0 || release {
		t.Fatal("empty workspace repeatedly changed the heap policy")
	}
}

func TestDesktopHeapOnlyReclaimsOnceAfterLargeClose(t *testing.T) {
	h := desktopHeap{enabled: true}
	h.lastRepositoryClosed()
	due := h.reclaimAfter
	if _, release := h.plan(due.Add(-time.Nanosecond), false, false, 0, reclaimHeap); release {
		t.Fatal("reclaimed during the reopen grace period")
	}
	if _, release := h.plan(due, false, true, 0, reclaimHeap); release || h.reclaimAfter.IsZero() {
		t.Fatal("busy workspace must defer reclamation")
	}
	if _, release := h.plan(due.Add(time.Second), false, false, 0, reclaimHeap); !release {
		t.Fatal("missed eligible close")
	}
	if _, release := h.plan(due.Add(time.Minute), false, false, 0, reclaimHeap); release {
		t.Fatal("same close triggered multiple collections")
	}
	h.lastRepositoryClosed()
	if _, release := h.plan(h.reclaimAfter, false, false, 0, reclaimHeap-1); release || !h.reclaimAfter.IsZero() {
		t.Fatal("small close should consume the request without a collection")
	}
	h.lastRepositoryClosed()
	if _, release := h.plan(h.reclaimAfter, true, true, 0, reclaimHeap); release || !h.reclaimAfter.IsZero() {
		t.Fatal("reopen retained an obsolete close")
	}
	h.lastRepositoryClosed()
	h.stop()
	if h != (desktopHeap{}) {
		t.Fatal("shutdown retained a pending collection")
	}
}

func TestDesktopHeapOnlyFinalRepositoryCloseArmsReclamation(t *testing.T) {
	a, first, wait := readingFixture(t)
	a.heap.enabled = true
	other := *first.repo
	other.Path = t.TempDir()
	other.Common = other.Path + "/.git"
	p := newPage(&other, "second", "history")
	a.sessions.Append(&session{repo: &other, pages: workspacenav.Of(p), workPages: map[string]*page{other.Path: p}})
	readRun(t, a, wait, "repo.close", cmdexec.Address{Repository: other.Identity()})
	if !a.heap.reclaimAfter.IsZero() {
		t.Fatal("closing a background repository armed reclamation")
	}
	before := time.Now()
	readRun(t, a, wait, "repo.close", cmdexec.Address{Repository: first.repo.Identity()})
	if a.sessions.Len() != 0 || a.heap.reclaimAfter.Before(before.Add(closeGrace)) {
		t.Fatal("last repository close did not schedule reclamation")
	}
	// The window can be in the middle of opening a replacement before
	// that session appears in the roster. The request must wait.
	a.heap.reclaimAfter = before
	a.openJob.Busy = true
	a.maintainDesktopHeap()
	if a.heap.reclaimAfter.IsZero() {
		t.Fatal("an in-flight open was ignored")
	}
}
