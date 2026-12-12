package app

import (
	"os"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"time"
)

const (
	largeLiveHeap = 64 << 20
	smallLiveHeap = 48 << 20
	reclaimHeap   = 128 << 20
	closeGrace    = 2 * time.Second
	largeHeapGC   = 75
	defaultGC     = 100
)

// The desktop process owns this policy on the window thread. Sample the
// previous collection's live bytes, not allocations since that collection.
// Separate thresholds avoid changing the pacer on every tab switch.
type desktopHeap struct {
	enabled      bool
	compact      bool
	reclaimAfter time.Time
}

func newDesktopHeap() desktopHeap {
	_, gc := os.LookupEnv("GOGC")
	_, limit := os.LookupEnv("GOMEMLIMIT")
	return desktopHeap{enabled: runtime.GOOS == "darwin" && !gc && !limit}
}

func (h *desktopHeap) lastRepositoryClosed() {
	if h.enabled {
		h.reclaimAfter = time.Now().Add(closeGrace)
	}
}

// Consume an empty-workspace request at most once. A reopen invalidates it,
// including when another command is still being prepared.
func (h *desktopHeap) plan(now time.Time, open, busy bool, live, heap uint64) (percent int, reclaim bool) {
	if !h.enabled {
		return
	}
	if open {
		h.reclaimAfter = time.Time{}
	} else if !busy && !h.reclaimAfter.IsZero() && !now.Before(h.reclaimAfter) {
		h.reclaimAfter = time.Time{}
		reclaim = heap >= reclaimHeap
	}
	if !h.compact && open && live >= largeLiveHeap {
		h.compact, percent = true, largeHeapGC
	} else if h.compact && (!open || live <= smallLiveHeap) {
		h.compact, percent = false, defaultGC
	}
	return
}

// Use the existing window maintenance tick even when external Git reads
// are paused. Never keep an App, session or page alive for a collection.
func (a *App) maintainDesktopHeap() {
	h := &a.heap
	open := a.sessions.Len() != 0
	if a.closing || !h.enabled || !open && !h.compact && h.reclaimAfter.IsZero() {
		return
	}
	samples := [...]metrics.Sample{
		{Name: "/gc/heap/live:bytes"},
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/memory/classes/heap/unused:bytes"},
		{Name: "/memory/classes/heap/free:bytes"},
	}
	metrics.Read(samples[:])
	heap := samples[1].Value.Uint64() + samples[2].Value.Uint64() + samples[3].Value.Uint64()
	busy := !open && (a.openJob.busy || len(a.openQueue) != 0 || a.commands.active != nil || a.externalCommandPending())
	percent, reclaim := h.plan(time.Now(), open, busy, samples[0].Value.Uint64(), heap)
	if percent != 0 {
		debug.SetGCPercent(percent)
	}
	if reclaim {
		go debug.FreeOSMemory()
	}
}

func (h *desktopHeap) stop() {
	if h.compact {
		debug.SetGCPercent(defaultGC)
	}
	*h = desktopHeap{}
}
