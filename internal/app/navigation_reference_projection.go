package app

// Cross-feature coordination. Offer navigation actions for the branch and tag badges
// displayed on a commit.

import (
	"xggit/internal/navigationview"
	"xggit/internal/refname"
)

func (a *App) badgeNavigationItems(plan *navigationMenuPlan, badge refname.Badge) []navigationview.MenuItem {
	local := a.navigationReferenceMenu(plan, sideRow{Kind: badge.Kind, Target: badge.Target, Path: badge.Path, Label: badge.Label})
	if badge.Upstream == "" {
		return local
	}
	return []navigationview.MenuItem{{Label: badge.Label, Children: local}, {Label: refname.Label(badge.Upstream), Children: a.navigationReferenceMenu(plan, sideRow{Kind: "remote", Target: badge.Upstream, Label: refname.Label(badge.Upstream)})}}
}
