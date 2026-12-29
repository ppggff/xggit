package app

// Cross-feature coordination. Connect history movement, background updates and column layouts
// to guarded presentation publication.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

func (h *historyHost) display(path history.CommandPath, plan history.Plan) (feature.Intent[history.Host], error) {
	change := displayChange{}
	switch path {
	case history.FindDisplay:
		change.plan = func(a *App, p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
			return p.historyFindPlan(plan, a.navigationFocus())
		}
	case history.BackgroundDisplay:
		change.plan = func(a *App, p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
			return p.backgroundPlan(a.sessionForPage(p), plan)
		}
	case history.ColumnsDisplay:
		change.policy.Columns = true
		change.plan = func(a *App, p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
			if p == nil {
				err = fmt.Errorf("请等待页面恢复完成")
				return
			}
			tab := a.tabLayouts[p.Kind()]
			layout, err := plan.ColumnChange(p.Kind(), tablecolumns.Columns(tab.Primary), p.restoreUnfinished())
			if err != nil {
				return
			}
			before, after = layout.Before, layout.After
			tab.Primary = ui.TableLayout(layout.Layout)
			swap = func() { a.setTabLayout(p.Kind(), tab) }
			return
		}
	default:
		return nil, fmt.Errorf("missing history display contract: %s", plan.Command)
	}
	v, err := h.a.prepareDisplay(plan.Command, cmdexec.Address{Repository: plan.Repository, Page: plan.Page}, false, change)
	if err != nil {
		return nil, err
	}
	return coordinateRead[history.Host](h.a, v), nil
}
