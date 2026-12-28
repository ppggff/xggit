package app

// Cross-feature coordination. Bind condition removal or sort changes to the live page and its
// applied index.

import (
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func validateHistoryConfiguration(id string, args history.Plan, s *session, p *page) error {
	if id != "history.order" && id != "history.condition.remove" {
		return nil
	}
	var keys []string
	if id == "history.condition.remove" && args.Target != "all" && hasHistory(p) && !p.restoreUnfinished() {
		for _, condition := range historyConditions(p) {
			keys = append(keys, condition.Key)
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
	a.readHistoryQuery(v.owner, v.origin, withoutHistoryConditions(v.origin, v.origin.conditionBase(), v.historyPlan.Target))
}

func historyConditions(p *page, locale ...string) []history.Condition {
	return p.timeline.AppliedConditions(p.Kind() == pagekind.File, localeText(locale))
}

func withoutHistoryConditions(p *page, q gitread.Query, keys ...string) gitread.Query {
	return history.WithoutConditions(q, p.Kind() == pagekind.File, keys...)
}
