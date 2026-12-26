package app

// Cross-feature coordination. Bind condition removal or sort changes to the live
// page and its applied index.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
)

func validateHistoryConfiguration(id string, args cmdexec.Args, s *session, p *page) error {
	if id != "history.order" && id != "history.condition.remove" {
		return nil
	}
	var keys []string
	if id == "history.condition.remove" && args.Target != "all" && hasHistory(p) && !p.restoreUnfinished() {
		for _, condition := range historyConditions(s, p) {
			keys = append(keys, condition.key)
		}
	}
	return (history.Conditions{History: hasHistory(p), Restoring: p != nil && p.restoreUnfinished()}).CheckConfiguration(id, args.Target, keys)
}

func (a *App) applyHistoryConfiguration(v *readLifecycleIntent) {
	if v.id == "history.order" {
		// The order is part of the index identity. Publish both together
		// after Git succeeds, leaving the current window usable on failure.
		a.history(v.owner, v.origin, false)
		return
	}
	a.readHistoryQuery(v.owner, v.origin, withoutHistoryConditions(v.origin, v.origin.conditionBase(), v.args.Target))
}
