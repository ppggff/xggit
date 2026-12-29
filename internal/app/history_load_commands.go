package app

// Cross-feature coordination. Availability and window identity come from the applied history.
// The app supplies the live job and guard.

import (
	"xggit/internal/feature/history"
)

type UIHistoryWindow = history.Window

type historyLoadIntent = history.Load

func historyWindow(p *page) *UIHistoryWindow {
	return history.WindowFor(p.Kind(), p.timeline, p.historyIndex)
}

func (a *App) applyHistoryLoad(v *readLifecycleIntent) error {
	p := v.origin
	all, err := v.load.Continue(p.timeline, p.historyIndex, historyConditionsFor(p), v.historyPlan.Mode, a.prefs.HistoryBatch == 0, func() bool { return v.originGuard.Matches(a.liveOpenPageGuard(v.owner, p)) })
	if err != nil {
		return err
	}
	a.historyMode(v.owner, p, true, all)
	return nil
}
