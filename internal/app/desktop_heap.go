package app

// Cross-feature coordination. Schedule heap maintenance around window activity and repository
// lifetimes.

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
	highLiveHeap  = 96 << 20
	midLiveHeap   = 80 << 20
	reclaimHeap   = 32 << 20
	closeGrace    = 2 * time.Second
	largeHeapGC   = 75
	highHeapGC    = 45
	defaultGC     = 100
)

// The desktop process owns this policy on the window thread. Sample the
// previous collection's live bytes, not allocations since that collection.
// Separate thresholds avoid changing the pacer on every tab switch.
type desktopHeap struct {
	enabled      bool
	growth       int // zero while using the runtime default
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
// including when another command is still being prepared. Use the current
// committed heap here. A closed history may fill it until the next GC.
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
	// A large live set already gives the allocator substantial headroom.
	// Tighten growth only in the upper band. Each band has a lower exit
	// threshold, including when a single sample crosses both boundaries.
	var next int
	switch {
	case !open || live <= smallLiveHeap:
	case live >= highLiveHeap || h.growth == highHeapGC && live > midLiveHeap:
		next = highHeapGC
	case live >= largeLiveHeap || h.growth != 0:
		next = largeHeapGC
	}
	if h.growth != next {
		h.growth, percent = next, next
		if next == 0 {
			percent = defaultGC
		}
	}
	return
}

// Use the existing window maintenance tick even when external Git reads
// are paused. Never keep an App, session or page alive for a collection.
func (a *App) maintainDesktopHeap() {
	h := &a.heap
	open := a.sessions.Len() != 0
	if a.closing || !h.enabled || !open && h.growth == 0 && h.reclaimAfter.IsZero() {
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
	busy := !open && (a.openJob.Busy || len(a.openQueue) != 0 || a.commands.active != nil || a.externalCommandPending())
	percent, reclaim := h.plan(time.Now(), open, busy, samples[0].Value.Uint64(), heap)
	if percent != 0 {
		debug.SetGCPercent(percent)
	}
	if reclaim {
		go debug.FreeOSMemory()
	}
}

func (h *desktopHeap) stop() {
	if h.growth != 0 {
		debug.SetGCPercent(defaultGC)
	}
	*h = desktopHeap{}
}

func (a *App) startHeapMonitor() { a.heap = newDesktopHeap() }
func (a *App) stopHeapMonitor()  { a.heap.stop() }
