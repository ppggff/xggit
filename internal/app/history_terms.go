package app

// Cross-feature coordination. Adapt shared search commands and cache the editor’s current
// condition projection.

import (
	"xggit/internal/feature/history"
	"xggit/internal/workspacesnapshot"
)

type historyLocateConditions = history.LocateCriteria

func (p *page) resolveLocate(find workspacesnapshot.AppListFind) *historyLocateConditions {
	p.locateConditions = p.locateConditions.Resolve(find)
	return p.locateConditions
}
