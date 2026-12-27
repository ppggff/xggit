package app

// Native mount. Tie external change polling to window focus, minimization and close events.

import (
	"time"

	"xggit/internal/feature/external"
)

func (a *App) setExternalForeground(active bool) {
	a.externalWindow = a.externalWindow.WithForeground(active)
	if !active {
		a.stopExternalChecks()
	}
}

func (a *App) stopExternalChecks() {
	for _, s := range a.sessions.All() {
		s.externalJob.Stop()
	}
}

func (a *App) startExternalMonitor() {
	a.startHeapMonitor()
	a.externalWindow = external.NewWindow(a.win.IsFocused() && !a.win.IsMinimized())
	done := make(chan struct{})
	a.win.OnClosed(func() {
		close(done)
		a.stopHeapMonitor()
		a.stopExternalChecks()
	})
	a.win.OnFocus(func() {
		a.win.Update(func() {
			a.setExternalForeground(true)
			a.maintainExternalReads()
		})
	})
	pause := func() { a.win.Update(func() { a.setExternalForeground(false) }) }
	a.win.OnBlur(pause)
	a.win.OnMinimize(pause)
	go func() {
		ticker := time.NewTicker(external.CheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				a.win.Update(func() {
					a.maintainDesktopHeap()
					a.maintainExternalReads()
					a.updates.WatchInbox(a.updatesHost())
				})
			}
		}
	}()
}
