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

// ColumnsRequest is the arguments of such a command.
type ColumnsRequest struct {
	ColumnOrder     []string              `json:"columnOrder,omitempty"`
	ColumnWidths    []cmdexec.ColumnWidth `json:"columnWidths,omitempty"`
	Reset           bool                  `json:"reset,omitempty"`
	ProjectionToken string                `json:"projectionToken,omitempty"`
	Repository      string                `json:"repository,omitempty"`
	Page            string                `json:"page,omitempty"`
}

// ColumnsRequestOf reads them from the arguments that the application's own
// commands share.
func ColumnsRequestOf(args ColumnEdit) ColumnsRequest {
	return ColumnsRequest{ColumnOrder: args.ColumnOrder, ColumnWidths: args.ColumnWidths, Reset: args.Reset != nil && *args.Reset, ProjectionToken: args.ProjectionToken, Repository: args.Repository, Page: args.Page}
}

// ArrangeColumns is the arrangement a command asks for. It refuses one that was
// chosen from columns that have changed since.
func ArrangeColumns(table string, columns tablecolumns.Table, current tablecolumns.Columns, args ColumnsRequest) (tablecolumns.Columns, error) {
	if args.ProjectionToken != "" && args.ProjectionToken != NewColumnsState(current).Token {
		return tablecolumns.Columns{}, fmt.Errorf("%s列布局已变化", table)
	}
	edit := tablecolumns.Edit{Order: args.ColumnOrder, Reset: args.Reset}
	if args.ColumnWidths != nil {
		edit.Widths = make([]tablecolumns.TextWidth, 0, len(args.ColumnWidths))
		for _, w := range args.ColumnWidths {
			edit.Widths = append(edit.Widths, tablecolumns.TextWidth(w))
		}
	}
	return columns.Apply(current, edit)
}

// ColumnEdit distinguishes a request to reset the layout from sending an empty order.
type ColumnEdit struct {
	cmdexec.Empty
	ColumnOrder     []string              `json:"columnOrder,omitempty"`
	ColumnWidths    []cmdexec.ColumnWidth `json:"columnWidths,omitempty"`
	Reset           *bool                 `json:"reset,omitempty"`
	ProjectionToken string                `json:"projectionToken,omitempty"`
	Repository      string                `json:"repository,omitempty"`
	Page            string                `json:"page,omitempty"`
}

// ColumnArguments ask for the arrangement a person dragged into place, or for
// the default when nothing is arranged.
func ColumnArguments(v tablecolumns.Layout) ColumnEdit {
	if len(v.Order) == 0 && len(v.Widths) == 0 {
		return ColumnEdit{Reset: cmdexec.Bool(true)}
	}
	return ColumnEdit{ColumnOrder: slices.Clone(v.Order), ColumnWidths: columnWidths(v.Widths)}
}

func ColumnsPresentation(kind string, columns tablecolumns.Columns) PresentationSummary {
	raw, _ := json.Marshal(tablecolumns.Of(columns))
	return PresentationSummary{Kind: kind, Field: "columns", Value: string(raw)}
}

// ColumnsHost keeps the arrangement of the table on the page a command names.
type ColumnsHost interface {
	Host
	// Place is where the page reads from, and what has to stay the same until the
	// command is done.
	Place() (location string, guard cmdkernel.Guard)
	Columns() tablecolumns.Columns
	// SetColumns arranges the table of every page of that kind.
	SetColumns(tablecolumns.Columns)
	// SaveColumns writes the workspace file. It answers whether there is one.
	SaveColumns(*cmdexec.Execution) (bool, error)
	// Commit installs a change of the page under its guard.
	Commit(*cmdexec.Execution, []cmdkernel.Effect, func()) error
}

// Table is one that a command arranges.
type Table struct {
	Command, Name string // Name begins what the command says about it
	Kind          string // in receipts
	Columns       tablecolumns.Table
}

type arrangement[H ColumnsHost] struct {
	table         Table
	columns       tablecolumns.Columns
	before, after PresentationSummary
}

// Arrange prepares the command that arranges the table of a page.
func Arrange[H ColumnsHost](h H, table Table, args ColumnsRequest) (Intent[H], error) {
	current := h.Columns()
	next, err := ArrangeColumns(table.Name, table.Columns, current, args)
	if err != nil {
		return nil, err
	}
	return &arrangement[H]{table: table, columns: next, before: ColumnsPresentation(table.Kind, current), after: ColumnsPresentation(table.Kind, next)}, nil
}

func (v *arrangement[H]) Start(h H) (Start, error) {
	location, guard := h.Place()
	return ReadingStart(v.table.Command, location, guard, PresentationFact.Of(&v.after)), nil
}

// Apply saves an arrangement that is there already, because saving it may have
// failed the last time.
func (v *arrangement[H]) Apply(h H, e *cmdexec.Execution) error {
	_, guard := h.Place()
	after := cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{PresentationFact.Of(&v.after)}}
	if v.before != v.after {
		before := cmdkernel.Target{Owner: guard.Owner, Facts: cmdkernel.Facts{PresentationFact.Of(&v.before)}}
		if h.Commit(e, []cmdkernel.Effect{{Kind: "reading.presentation.applied", Before: before, After: after}}, func() { h.SetColumns(v.columns) }) != nil {
			return fmt.Errorf("阅读操作已失效")
		}
	}
	kept, err := h.SaveColumns(e)
	return ConfirmColumns(kept, err, func() bool {
		return h.Commit(e, []cmdkernel.Effect{{Kind: v.table.Command + ".saved", Before: cmdkernel.Target{Owner: guard.Owner}, After: after}}, func() {}) == nil
	})
}

func (v ColumnEdit) WithOwner(owner cmdexec.Address) cmdexec.Payload {
	v.Repository, v.Page = owner.Repository, owner.Page
	return v
}

// ConfirmColumns acknowledges only an actual save. A failed write leaves
// the applied layout in place, so the same command can retry persistence.
func ConfirmColumns(kept bool, err error, confirm func() bool) error {
	if err != nil {
		return fmt.Errorf("列布局已应用，会话保存失败：%w", err)
	}
	if kept && !confirm() {
		return fmt.Errorf("列布局保存结算已失效")
	}
	return nil
}
