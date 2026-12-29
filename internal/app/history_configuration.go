package app

// Cross-feature coordination. Bind condition removal or sort changes to the live page and its
// applied index.

import (
	"xggit/internal/feature/history"
	"xggit/internal/pagekind"
)

func validateHistoryConfiguration(id string, args history.Plan, s *session, p *page) error {
	if p == nil {
		var kind pagekind.Kind
		return (history.State{}).ValidateConfiguration(id, args.Target, kind, false, english.Text(nil))
	}
	return p.timeline.ValidateConfiguration(id, args.Target, p.Kind(), p.restoreUnfinished(), english.Text(nil))
}

func (a *App) applyHistoryConfiguration(v *readLifecycleIntent) error {
	if history.IsOrder(v.id) {
		// The order is part of the index identity. Publish both together
		// after Git succeeds, leaving the current window usable on failure.
		a.history(v.owner, v.origin, false)
		return nil
	}
	a.readHistoryQuery(v.owner, v.origin, history.WithoutConditions(v.origin.conditionBase(), v.origin.Kind() == pagekind.File, v.historyPlan.Target))
	return nil
}
