package app

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

var blameColumns = tablecolumns.Table{
	IDs:    []string{"commit", "author", "line", "text"},
	Titles: map[string]string{"提交": "commit", "Commit": "commit", "作者": "author", "Author": "author", "行": "line", "Line": "line", "内容": "text", "Content": "text"},
}

func blameColumnsDefinition() commandDefinition {
	return commandDefinition{contract: contract(availableBase, stateTabLayout, feature.ResultReading), handler: handleReadLifecycle, admission: feature.AdmitExplicitOwner, undo: undoNone, repository: true, page: true, action: "layout", UICommandSpec: UICommandSpec{ID: "blame.columns", Title: "设置Blame列布局", Parameters: feature.ColumnParameters("Blame")}}
}

func (a *App) blameColumnsState(p *page) *feature.ColumnsState {
	if p.kind != pagekind.Blame {
		return nil
	}
	return feature.NewColumnsState(tablecolumns.Columns(a.tabLayouts[p.kind].Primary))
}

func (a *App) prepareBlameColumns(p *page, args cmdexec.Args) (ui.TableLayout, error) {
	if p.kind != pagekind.Blame {
		return ui.TableLayout{}, fmt.Errorf("当前页面不支持Blame列布局")
	}
	layout, err := feature.ArrangeColumns("Blame", blameColumns, tablecolumns.Columns(a.tabLayouts[p.kind].Primary), args)
	return ui.TableLayout(layout), err
}
