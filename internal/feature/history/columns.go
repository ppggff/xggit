package history

import (
	"xggit/internal/feature"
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
