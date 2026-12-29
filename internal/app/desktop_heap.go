package app

// Cross-feature coordination. Schedule heap maintenance around window activity and repository
// lifetimes.

import "xggit/internal/desktopheap"

func (a *App) maintainDesktopHeap() {
	if a.closing {
		return
	}
	a.heap.Maintain(a.sessions.Len() != 0, func() bool {
		return a.openJob.Busy || len(a.openQueue) != 0 || a.commands.active != nil || a.externalCommandPending()
	})
}

func (a *App) startHeapMonitor() { a.heap = desktopheap.New() }
func (a *App) stopHeapMonitor()  { a.heap.Stop() }
