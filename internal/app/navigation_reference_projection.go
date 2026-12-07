package app

import "xggit/internal/navigationview"

func (a *App) badgeNavigationItems(plan *navigationMenuPlan, badge refBadge) []navigationview.MenuItem {
	local := a.navigationReferenceMenu(plan, sideRow{Kind: badge.kind, Target: badge.target, Path: badge.path, Label: badge.label})
	if badge.upstream == "" {
		return local
	}
	return []navigationview.MenuItem{{Label: badge.label, Children: local}, {Label: refLabel(badge.upstream), Children: a.navigationReferenceMenu(plan, sideRow{Kind: "remote", Target: badge.upstream, Label: refLabel(badge.upstream)})}}
}
