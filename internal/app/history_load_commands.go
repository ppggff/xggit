package app

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
)

// Cross-feature coordination. Availability and window identity come
// from the applied history. The app supplies the live job and guard.
type UIHistoryWindow = history.Window

var historyWindowFact = history.HistoryWindowFact

type historyLoadIntent = history.Load

func historyWindow(p *page) *UIHistoryWindow {
	if !hasHistory(p) {
		return nil
	}
	v := p.timeline.Window(p.historyIndex)
	return &v
}
func prepareHistoryLoad(p *page, args cmdexec.Args) (*historyLoadIntent, error) {
	return p.timeline.PrepareLoad(historyConditionsFor(p), args.Mode, p.historyIndex)
}

func (a *App) applyHistoryLoad(v *readLifecycleIntent) error {
	p := v.origin
	if reason := historyConditionsFor(p).Disabled("history.load", v.args.Mode); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if !v.originGuard.Matches(a.liveOpenPageGuard(v.owner, p)) || !v.load.Matches(p.timeline, p.historyIndex) {
		return fmt.Errorf("历史范围已变化，请重新加载")
	}
	// Continuations use the applied query and its existing HistoryIndex. Input drafts are
	// never submitted; all also covers an omitted prefix of a located window.
	a.historyMode(v.owner, p, true, v.args.Mode == "all" || a.prefs.HistoryBatch == 0)
	return nil
}
