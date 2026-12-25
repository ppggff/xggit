package app

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

var filesColumns = tablecolumns.Table{
	IDs:    []string{"name", "status", "stats"},
	Titles: map[string]string{"": "name", "状态": "status", "Status": "status", "行数": "stats", "Lines": "stats"},
}

func filesColumnsDefinition() commandDefinition {
	return commandDefinition{contract: contract(availableBase, stateTabLayout, feature.ResultReading), handler: handleReadLifecycle, admission: feature.AdmitExplicitOwner, undo: undoNone, repository: true, page: true, action: "layout", UICommandSpec: UICommandSpec{ID: "files.columns", Title: "设置文件列布局", Parameters: feature.ColumnParameters("文件")}}
}

func (a *App) filesColumnsState(p *page) *feature.ColumnsState {
	if !readingPage(p) {
		return nil
	}
	return feature.NewColumnsState(tablecolumns.Columns(a.tabLayouts[p.kind].Files))
}

func (a *App) prepareFilesColumns(p *page, args cmdexec.Args) (ui.TableLayout, error) {
	if !readingPage(p) {
		return ui.TableLayout{}, fmt.Errorf("当前页面不支持文件列布局")
	}
	layout, err := feature.ArrangeColumns("文件", filesColumns, tablecolumns.Columns(a.tabLayouts[p.kind].Files), feature.ColumnsRequestOf(args))
	return ui.TableLayout(layout), err
}
