package app

import (
	"github.com/egoist/mygo/ui"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"
)

// These fixtures mount the real isolated menu against Core's frozen requests.
// Production history/sidebar widgets use their own closed event ports.
type navigationMenuTestFrame struct {
	plan  *navigationMenuPlan
	items []navigationview.MenuItem
}

func navigationMenuFixture(plan *navigationMenuPlan, items []navigationview.MenuItem) navigationMenuTestFrame {
	return navigationMenuTestFrame{plan, items}
}
func referenceMenuFixture(a *App, s *session, row sideRow) navigationMenuTestFrame {
	plan := a.newNavigationMenuPlan(s)
	return navigationMenuFixture(plan, a.navigationReferenceMenu(plan, row))
}
func renderNavigationMenuFixture(a *App, menu *ui.Menu, frame navigationMenuTestFrame) {
	if !a.navigationMenuValid(frame.plan) {
		navigationui.Menu(menu, []navigationview.MenuItem{{Label: a.tr("所选命令已不可用"), Disabled: true}}, navigationui.Action{})
		return
	}
	for _, action := range navigationui.Menu(menu, frame.items, navigationui.Action{Scene: frame.plan.run, Token: frame.plan.token}) {
		if action.Kind != navigationview.MenuAction || action.Scene != frame.plan.run || action.Token != frame.plan.token || !a.navigationMenuValid(frame.plan) {
			return
		}
		request, ok := frame.plan.requests[action.Target]
		if !ok {
			return
		}
		a.ExecuteUICommand(request)
	}
}
