package app

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/historyview"
	"xggit/internal/pagekind"

	"github.com/egoist/mygo/ui"
)

type UIHistoryColumns struct {
	Version int                   `json:"version"`
	Token   string                `json:"token"`
	Order   []string              `json:"order"`
	Widths  []cmdexec.ColumnWidth `json:"widths"`
}

func historyColumnsDefinition() commandDefinition {
	return commandDefinition{contract: contract(availableBase, stateTabLayout, feature.ResultReading), handler: handleReadLifecycle, admission: feature.AdmitExplicitOwner, undo: undoNone, repository: true, page: true, action: "layout", UICommandSpec: UICommandSpec{ID: "history.columns", Title: "设置历史列布局", Parameters: []feature.Parameter{
		{Name: "columnOrder", Title: "列顺序", Type: "string[]"},
		{Name: "columnWidths", Title: "列宽", Type: "object[]", Fields: []feature.Parameter{{Name: "id", Title: "列 ID", Type: "string", Required: true}, {Name: "width", Title: "列宽", Type: "string", Required: true}}},
		{Name: "reset", Title: "恢复默认列", Type: "boolean"},
		{Name: "projectionToken", Title: "历史列版本", Type: "string"},
		{Name: "repository", Title: "仓库身份", Type: "string"}, {Name: "page", Title: "页面 ID", Type: "string"},
	}}}
}
func historyColumnID(id string) bool {
	return slices.Contains([]string{"graph", "subject", "author", "date", "id"}, id)
}
func (a *App) historyColumnsState(p *page) *UIHistoryColumns {
	h := p.historyState()
	if h == nil && (p == nil || p.kind != pagekind.Compare) {
		return nil
	}
	v := historyColumnValues(a.tabLayouts[p.kind].Primary)
	out := &UIHistoryColumns{Version: 1, Token: cmdkernel.Key(v), Order: slices.Clone(v.Order), Widths: []cmdexec.ColumnWidth{}}
	for _, column := range v.Widths {
		out.Widths = append(out.Widths, cmdexec.ColumnWidth{ID: column.ID, Width: strconv.FormatFloat(float64(column.Width), 'f', -1, 32)})
	}
	return out
}
func (a *App) prepareHistoryColumns(p *page, args cmdexec.Args) (ui.TableLayout, error) {
	h := p.historyState()
	if h == nil && (p == nil || p.kind != pagekind.Compare) {
		return ui.TableLayout{}, fmt.Errorf("当前页面不支持历史列布局")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.historyColumnsState(p).Token {
		return ui.TableLayout{}, fmt.Errorf("历史列布局已变化")
	}
	return prepareTableColumns(a.tabLayouts[p.kind].Primary, args, historyColumnID)
}
func prepareTableColumns(current ui.TableLayout, args cmdexec.Args, valid func(string) bool) (ui.TableLayout, error) {
	layout := ui.TableLayout{Order: slices.Clone(current.Order), Widths: map[string]float32{}}
	for id, width := range current.Widths {
		layout.Widths[id] = width
	}
	if args.Reset != nil && *args.Reset {
		if args.ColumnOrder != nil || args.ColumnWidths != nil {
			return ui.TableLayout{}, fmt.Errorf("恢复默认列不接受自定义布局")
		}
		return ui.TableLayout{}, nil
	}
	if args.ColumnOrder == nil && args.ColumnWidths == nil {
		return ui.TableLayout{}, fmt.Errorf("请提供列布局或恢复默认")
	}
	if args.ColumnOrder != nil {
		seen := map[string]bool{}
		for _, id := range args.ColumnOrder {
			if !valid(id) || seen[id] {
				return ui.TableLayout{}, fmt.Errorf("无效或重复表格列 ID")
			}
			seen[id] = true
		}
		layout.Order = slices.Clone(args.ColumnOrder)
	}
	if args.ColumnWidths != nil {
		layout.Widths = map[string]float32{}
		for _, column := range args.ColumnWidths {
			width, err := strconv.ParseFloat(column.Width, 32)
			if _, exists := layout.Widths[column.ID]; exists || !valid(column.ID) || err != nil || math.IsNaN(width) || math.IsInf(width, 0) || width <= 0 || width > 10000 {
				return ui.TableLayout{}, fmt.Errorf("无效或重复表格列宽")
			}
			layout.Widths[column.ID] = float32(width)
		}
	}
	return layout, nil
}
func historyColumnsPresentation(layout ui.TableLayout) feature.PresentationSummary {
	raw, _ := json.Marshal(historyColumnValues(layout))
	return feature.PresentationSummary{Kind: "history-columns", Field: "columns", Value: string(raw)}
}

// The installed workspace v2 predates stable table column IDs. Convert only
// known current title keys; this is snapshot installation, never command replay.
func installSavedHistoryColumns(layout ui.TableLayout, version int) ui.TableLayout {
	out := ui.TableLayout{Widths: map[string]float32{}}
	idFor := func(id string) string {
		if version == 0 {
			switch id {
			case "":
				return "graph"
			case "提交", "Commit":
				return "subject"
			case "作者", "Author":
				return "author"
			case "日期", "Date":
				return "date"
			case "ID":
				return "id"
			}
		}
		return id
	}
	for _, key := range layout.Order {
		id := idFor(key)
		if historyColumnID(id) && !slices.Contains(out.Order, id) {
			out.Order = append(out.Order, id)
		}
	}
	for key, width := range layout.Widths {
		id := idFor(key)
		if historyColumnID(id) && width > 0 && width <= 10000 && !math.IsNaN(float64(width)) && !math.IsInf(float64(width), 0) {
			out.Widths[id] = width
		}
	}
	return out
}
func historyColumnArguments(v historyview.ColumnLayout) cmdexec.Args {
	args := cmdexec.Args{ColumnOrder: slices.Clone(v.Order), ColumnWidths: []cmdexec.ColumnWidth{}}
	for _, column := range v.Widths {
		args.ColumnWidths = append(args.ColumnWidths, cmdexec.ColumnWidth{ID: column.ID, Width: strconv.FormatFloat(float64(column.Width), 'f', -1, 32)})
	}
	return args
}

func (a *App) saveReadingColumns(e *cmdexec.Execution, after feature.PresentationSummary) error {
	if err := a.checkpoint(true); err != nil {
		e.Fail("columns_save_failed", err.Error())
		return fmt.Errorf("列布局已应用，会话保存失败：%w", err)
	}
	if a.resume != nil {
		if !a.publishReadModel(e, e.Result.CommandID+".saved", cmdkernel.Target{}, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&after)}}, func() {}) {
			return fmt.Errorf("列布局保存结算已失效")
		}
	}
	return nil
}
