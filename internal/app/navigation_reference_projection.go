package app

// Cross-feature coordination. Offer navigation actions for the branch and tag badges
// displayed on a commit.

import (
	"xggit/internal/feature/sidebar"
	"xggit/internal/navigationview"
	"xggit/internal/refname"
)

func (a *App) badgeNavigationItems(plan *navigationMenuPlan, badge refname.Badge) []navigationview.MenuItem {
	return sidebar.BadgeItems(badge, func(row sideRow) []navigationview.MenuItem { return a.navigationReferenceMenu(plan, row) })
}
