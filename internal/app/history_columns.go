package app

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

var historyColumns = tablecolumns.Table{
	IDs:    []string{"graph", "subject", "author", "date", "id"},
	Titles: map[string]string{"": "graph", "提交": "subject", "Commit": "subject", "作者": "author", "Author": "author", "日期": "date", "Date": "date", "ID": "id"},
}

func historyColumnsDefinition() commandDefinition {
	return commandDefinition{contract: contract(availableBase, stateTabLayout, feature.ResultReading), handler: handleReadLifecycle, admission: feature.AdmitExplicitOwner, undo: undoNone, repository: true, page: true, action: "layout", UICommandSpec: UICommandSpec{ID: "history.columns", Title: "设置历史列布局", Parameters: feature.ColumnParameters("历史")}}
}

func (a *App) historyColumnsState(p *page) *feature.ColumnsState {
	if p.historyState() == nil && (p == nil || p.kind != pagekind.Compare) {
		return nil
	}
	return feature.NewColumnsState(tablecolumns.Columns(a.tabLayouts[p.kind].Primary))
}

func (a *App) prepareHistoryColumns(p *page, args cmdexec.Args) (ui.TableLayout, error) {
	if p.historyState() == nil && (p == nil || p.kind != pagekind.Compare) {
		return ui.TableLayout{}, fmt.Errorf("当前页面不支持历史列布局")
	}
	layout, err := feature.ArrangeColumns("历史", historyColumns, tablecolumns.Columns(a.tabLayouts[p.kind].Primary), feature.ColumnsRequestOf(args))
	return ui.TableLayout(layout), err
}

// saveColumns writes the workspace file and reports whether there is one.
func (a *App) saveColumns(e *cmdexec.Execution) (bool, error) {
	if err := a.checkpoint(true); err != nil {
		e.Fail("columns_save_failed", err.Error())
		return false, err
	}
	return a.resume != nil, nil
}

func (a *App) saveReadingColumns(e *cmdexec.Execution, after feature.PresentationSummary) error {
	kept, err := a.saveColumns(e)
	if err != nil {
		return fmt.Errorf("列布局已应用，会话保存失败：%w", err)
	}
	if kept {
		if !a.publishReadModel(e, e.Result.CommandID+".saved", cmdkernel.Target{}, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&after)}}, func() {}) {
			return fmt.Errorf("列布局保存结算已失效")
		}
	}
	return nil
}
