package app

import (
	"fmt"

	"xggit/internal/cmdexec"
)

func validateHistoryConfiguration(id string, args cmdexec.Args, s *session, p *page) error {
	if id != "history.order" && id != "history.condition.remove" {
		return nil
	}
	if !hasHistory(p) || p.restoreUnfinished() {
		return fmt.Errorf("当前页面不支持历史筛选")
	}
	if id == "history.condition.remove" && args.Target != "all" {
		for _, c := range historyConditions(s, p) {
			if c.key == args.Target {
				return nil
			}
		}
		return fmt.Errorf("筛选条件已变化，请重新选择")
	}
	return nil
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
