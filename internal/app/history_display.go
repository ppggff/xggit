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

func (h *historyHost) display(plan history.Plan) (feature.Intent[history.Host], error) {
	change := displayChange{}
	switch plan.Command {
	case "history.find":
		change.plan = func(a *App, p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
			return p.historyFindPlan(plan, a.navigationFocus())
		}
	case "history.background":
		change.plan = func(a *App, p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
			return p.backgroundPlan(a.sessionForPage(p), plan)
		}
	case "history.columns":
		change.columns = true
		change.plan = func(a *App, p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
			if p == nil || p.restoreUnfinished() {
				err = fmt.Errorf("请等待页面恢复完成")
				return
			}
			var layout ui.TableLayout
			layout, err = a.prepareHistoryColumns(p, *plan.Columns)
			if err != nil {
				return
			}
			tab := a.tabLayouts[p.Kind()]
			before, after = feature.ColumnsPresentation("history-columns", tablecolumns.Columns(tab.Primary)), feature.ColumnsPresentation("history-columns", tablecolumns.Columns(layout))
			tab.Primary = layout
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
