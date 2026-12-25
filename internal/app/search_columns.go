package app

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

var searchColumns = tablecolumns.Table{
	IDs:    []string{"path", "line", "text"},
	Titles: map[string]string{"文件": "path", "File": "path", "行": "line", "Line": "line", "内容": "text", "Content": "text"},
}

func searchColumnsDefinition() commandDefinition {
	return commandDefinition{contract: contract(availableBase, stateTabLayout, feature.ResultReading), handler: handleReadLifecycle, admission: feature.AdmitExplicitOwner, undo: undoNone, repository: true, page: true, action: "layout", UICommandSpec: UICommandSpec{ID: "search.columns", Title: "设置搜索列布局", Parameters: feature.ColumnParameters("搜索")}}
}

func (a *App) searchColumnsState(p *page) *feature.ColumnsState {
	if p.kind != pagekind.Search {
		return nil
	}
	return feature.NewColumnsState(tablecolumns.Columns(a.tabLayouts[p.kind].Primary))
}

func (a *App) prepareSearchColumns(p *page, args cmdexec.Args) (ui.TableLayout, error) {
	if p.listTarget() != nil {
		return ui.TableLayout{}, fmt.Errorf("请等待搜索恢复完成")
	}
	if p.kind != pagekind.Search {
		return ui.TableLayout{}, fmt.Errorf("当前页面不支持搜索列布局")
	}
	layout, err := feature.ArrangeColumns("搜索", searchColumns, tablecolumns.Columns(a.tabLayouts[p.kind].Primary), feature.ColumnsRequestOf(args))
	return ui.TableLayout(layout), err
}
