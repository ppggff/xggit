package feature

import (
	"encoding/json"
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/tablecolumns"
)

// ColumnsState is what a query tells about a table's arrangement.
type ColumnsState struct {
	Version int                   `json:"version"`
	Token   string                `json:"token"`
	Order   []string              `json:"order"`
	Widths  []cmdexec.ColumnWidth `json:"widths"`
}

func NewColumnsState(columns tablecolumns.Columns) *ColumnsState {
	v := tablecolumns.Of(columns)
	return &ColumnsState{Version: 1, Token: cmdkernel.Key(v), Order: v.Order, Widths: columnWidths(v.Widths)}
}

func columnWidths(widths []tablecolumns.Width) []cmdexec.ColumnWidth {
	out := []cmdexec.ColumnWidth{}
	for _, w := range widths {
		out = append(out, cmdexec.ColumnWidth(w.Text()))
	}
	return out
}

// ColumnParameters are those of a command that arranges a table. The table's
// name begins the title of the version it was read at.
func ColumnParameters(table string) []Parameter {
	return []Parameter{
		{Name: "columnOrder", Title: "列顺序", Type: "string[]"},
		{Name: "columnWidths", Title: "列宽", Type: "object[]", Fields: []Parameter{{Name: "id", Title: "列 ID", Type: "string", Required: true}, {Name: "width", Title: "列宽", Type: "string", Required: true}}},
		{Name: "reset", Title: "恢复默认列", Type: "boolean"},
		{Name: "projectionToken", Title: table + "列版本", Type: "string"},
		{Name: "repository", Title: "仓库身份", Type: "string"}, {Name: "page", Title: "页面 ID", Type: "string"},
	}
}

// ArrangeColumns is the arrangement a command asks for. It refuses one that was
// chosen from columns that have changed since.
func ArrangeColumns(table string, columns tablecolumns.Table, current tablecolumns.Columns, args cmdexec.Args) (tablecolumns.Columns, error) {
	if args.ProjectionToken != "" && args.ProjectionToken != NewColumnsState(current).Token {
		return tablecolumns.Columns{}, fmt.Errorf("%s列布局已变化", table)
	}
	edit := tablecolumns.Edit{Order: args.ColumnOrder, Reset: args.Reset != nil && *args.Reset}
	if args.ColumnWidths != nil {
		edit.Widths = make([]tablecolumns.TextWidth, 0, len(args.ColumnWidths))
		for _, w := range args.ColumnWidths {
			edit.Widths = append(edit.Widths, tablecolumns.TextWidth(w))
		}
	}
	return columns.Apply(current, edit)
}

// ColumnArguments ask for the arrangement a person dragged into place, or for
// the default when nothing is arranged.
func ColumnArguments(v tablecolumns.Layout) cmdexec.Args {
	if len(v.Order) == 0 && len(v.Widths) == 0 {
		return cmdexec.Args{Reset: cmdexec.Bool(true)}
	}
	return cmdexec.Args{ColumnOrder: slices.Clone(v.Order), ColumnWidths: columnWidths(v.Widths)}
}

func ColumnsPresentation(kind string, columns tablecolumns.Columns) PresentationSummary {
	raw, _ := json.Marshal(tablecolumns.Of(columns))
	return PresentationSummary{Kind: kind, Field: "columns", Value: string(raw)}
}
