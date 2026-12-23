package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"strconv"
	"xggit/internal/blameview"
	"xggit/internal/cmdkernel"
)

func blameColumnsDefinition() commandDefinition {
	parameters := historyColumnsDefinition().Parameters
	for i := range parameters {
		if parameters[i].Name == "projectionToken" {
			parameters[i].Title = "Blame列版本"
		}
	}
	return commandDefinition{contract: contract(availableBase, stateTabLayout, resultReading), handler: handleReadLifecycle, admission: admitExplicitOwner, undo: undoNone, repository: true, page: true, action: "layout", UICommandSpec: UICommandSpec{ID: "blame.columns", Title: "设置Blame列布局", Parameters: parameters}}
}
func blameColumnID(id string) bool {
	return slices.Contains([]string{"commit", "author", "line", "text"}, id)
}
func (a *App) blameColumnsState(p *page) *UIHistoryColumns {
	if p.kind != "blame" {
		return nil
	}
	v := historyColumnValues(a.tabLayouts[p.kind].Primary)
	out := &UIHistoryColumns{Version: 1, Token: cmdkernel.Key(v), Order: slices.Clone(v.Order), Widths: []historyColumnWidth{}}
	for _, w := range v.Widths {
		out.Widths = append(out.Widths, historyColumnWidth{ID: w.ID, Width: strconv.FormatFloat(float64(w.Width), 'f', -1, 32)})
	}
	return out
}
func (a *App) prepareBlameColumns(p *page, args uiCommandArgs) (ui.TableLayout, error) {
	if p.kind != "blame" {
		return ui.TableLayout{}, fmt.Errorf("当前页面不支持Blame列布局")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.blameColumnsState(p).Token {
		return ui.TableLayout{}, fmt.Errorf("Blame列布局已变化")
	}
	return prepareTableColumns(a.tabLayouts[p.kind].Primary, args, blameColumnID)
}
func blameColumnsPresentation(layout ui.TableLayout) cmdkernel.Presentation {
	v := historyColumnsPresentation(layout)
	v.Kind = "blame-columns"
	return v
}
func blameColumnArguments(order []string, widths []blameview.ColumnWidth) uiCommandArgs {
	args := uiCommandArgs{ColumnOrder: slices.Clone(order), ColumnWidths: []historyColumnWidth{}}
	for _, w := range widths {
		args.ColumnWidths = append(args.ColumnWidths, historyColumnWidth{ID: w.ID, Width: strconv.FormatFloat(float64(w.Width), 'f', -1, 32)})
	}
	if len(order) == 0 && len(widths) == 0 {
		args.ColumnOrder = nil
		args.ColumnWidths = nil
		args.Reset = uiBool(true)
	}
	return args
}
func installSavedBlameColumns(layout ui.TableLayout, version int) ui.TableLayout {
	out := ui.TableLayout{Widths: map[string]float32{}}
	idFor := func(id string) string {
		if version == 0 {
			switch id {
			case "提交", "Commit":
				return "commit"
			case "作者", "Author":
				return "author"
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
		if blameColumnID(id) && !slices.Contains(out.Order, id) {
			out.Order = append(out.Order, id)
		}
	}
	for key, width := range layout.Widths {
		id := idFor(key)
		if blameColumnID(id) && width > 0 && width <= 10000 && validHistoryCoordinate(float64(width)) {
			out.Widths[id] = width
		}
	}
	return out
}
