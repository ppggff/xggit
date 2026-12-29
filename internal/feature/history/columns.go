package history

import (
	"fmt"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
	"xggit/internal/tablecolumns"
)

var historyColumns = tablecolumns.Table{
	IDs:    []string{"graph", "subject", "author", "date", "id"},
	Titles: map[string]string{"": "graph", "提交": "subject", "Commit": "subject", "作者": "author", "Author": "author", "日期": "date", "Date": "date", "ID": "id"},
}

func ArrangeColumns(current tablecolumns.Columns, args feature.ColumnsRequest) (tablecolumns.Columns, error) {
	return feature.ArrangeColumns("历史", historyColumns, current, args)
}
func RestoreColumns(v tablecolumns.Columns, version int) tablecolumns.Columns {
	return historyColumns.Restore(v, version)
}

func supportsColumns(kind pagekind.Kind) bool {
	return kind.Traits().List == pagekind.Commits || kind == pagekind.Compare
}
func ColumnState(kind pagekind.Kind, current tablecolumns.Columns) *feature.ColumnsState {
	if !supportsColumns(kind) {
		return nil
	}
	return feature.NewColumnsState(current)
}

type ColumnChange struct {
	Before, After feature.PresentationSummary
	Layout        tablecolumns.Columns
}

func (v Plan) ColumnChange(kind pagekind.Kind, current tablecolumns.Columns, restoring bool) (ColumnChange, error) {
	if restoring {
		return ColumnChange{}, fmt.Errorf("请等待页面恢复完成")
	}
	if !supportsColumns(kind) {
		return ColumnChange{}, fmt.Errorf("当前页面不支持历史列布局")
	}
	next, err := ArrangeColumns(current, *v.Columns)
	if err != nil {
		return ColumnChange{}, err
	}
	return ColumnChange{Before: feature.ColumnsPresentation("history-columns", current), After: feature.ColumnsPresentation("history-columns", next), Layout: next}, nil
}
