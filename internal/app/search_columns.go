package app

import (
	"fmt"
	"slices"
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
	"xggit/internal/searchview"

	"github.com/egoist/mygo/ui"
)

func searchColumnsDefinition() commandDefinition {
	parameters := historyColumnsDefinition().Parameters
	for i := range parameters {
		if parameters[i].Name == "projectionToken" {
			parameters[i].Title = "搜索列版本"
		}
	}
	return commandDefinition{contract: contract(availableBase, stateTabLayout, feature.ResultReading), handler: handleReadLifecycle, admission: feature.AdmitExplicitOwner, undo: undoNone, repository: true, page: true, action: "layout", UICommandSpec: UICommandSpec{ID: "search.columns", Title: "设置搜索列布局", Parameters: parameters}}
}
func searchColumnID(id string) bool {
	return slices.Contains([]string{"path", "line", "text"}, id)
}
func (a *App) searchColumnsState(p *page) *UIHistoryColumns {
	if p.kind != pagekind.Search {
		return nil
	}
	v := historyColumnValues(a.tabLayouts[p.kind].Primary)
	out := &UIHistoryColumns{Version: 1, Token: cmdkernel.Key(v), Order: slices.Clone(v.Order), Widths: []cmdexec.ColumnWidth{}}
	for _, w := range v.Widths {
		out.Widths = append(out.Widths, cmdexec.ColumnWidth{ID: w.ID, Width: strconv.FormatFloat(float64(w.Width), 'f', -1, 32)})
	}
	return out
}
func (a *App) prepareSearchColumns(p *page, args cmdexec.Args) (ui.TableLayout, error) {
	if p.listTarget() != nil {
		return ui.TableLayout{}, fmt.Errorf("请等待搜索恢复完成")
	}
	if p.kind != pagekind.Search {
		return ui.TableLayout{}, fmt.Errorf("当前页面不支持搜索列布局")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.searchColumnsState(p).Token {
		return ui.TableLayout{}, fmt.Errorf("搜索列布局已变化")
	}
	return prepareTableColumns(a.tabLayouts[p.kind].Primary, args, searchColumnID)
}
func searchColumnsPresentation(layout ui.TableLayout) feature.PresentationSummary {
	v := historyColumnsPresentation(layout)
	v.Kind = "search-columns"
	return v
}
func searchColumnArguments(order []string, widths []searchview.ColumnWidth) cmdexec.Args {
	args := cmdexec.Args{ColumnOrder: slices.Clone(order), ColumnWidths: []cmdexec.ColumnWidth{}}
	for _, w := range widths {
		args.ColumnWidths = append(args.ColumnWidths, cmdexec.ColumnWidth{ID: w.ID, Width: strconv.FormatFloat(float64(w.Width), 'f', -1, 32)})
	}
	if len(order) == 0 && len(widths) == 0 {
		args.ColumnOrder = nil
		args.ColumnWidths = nil
		args.Reset = cmdexec.Bool(true)
	}
	return args
}
func installSavedSearchColumns(layout ui.TableLayout, version int) ui.TableLayout {
	out := ui.TableLayout{Widths: map[string]float32{}}
	idFor := func(id string) string {
		if version == 0 {
			switch id {
			case "文件", "File":
				return "path"
			case "行", "Line":
				return "line"
			case "内容", "Content":
				return "text"
			}
		}
		return id
	}
	for _, key := range layout.Order {
		id := idFor(key)
		if searchColumnID(id) && !slices.Contains(out.Order, id) {
			out.Order = append(out.Order, id)
		}
	}
	for key, width := range layout.Widths {
		id := idFor(key)
		if searchColumnID(id) && width > 0 && width <= 10000 && validHistoryCoordinate(float64(width)) {
			out.Widths[id] = width
		}
	}
	return out
}
