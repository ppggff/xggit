// Package searchview contains detached immutable Search result projections.
package searchview

import (
	"slices"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

type TextRange struct{ Start, End int }
type Row struct {
	Hint       string
	Path, Text string
	Line       int
	Ranges     []TextRange
}
type DocumentValues struct {
	ID, Revision, Query string
	Regexp, Subset      bool
}
type Document struct {
	values DocumentValues
	rows   []Row
}

func NewDocument(values DocumentValues, rows []Row) Document {
	return Document{values: values, rows: cloneRows(rows)}
}
func (d Document) Values() DocumentValues { return d.values }

// WithValues names the same rows differently.
func (d Document) WithValues(values DocumentValues) Document {
	d.values = values
	return d
}
func (d Document) Len() int { return len(d.rows) }
func (d Document) Row(index int) (Row, bool) {
	if index < 0 || index >= len(d.rows) {
		return Row{}, false
	}
	row := d.rows[index]
	row.Ranges = slices.Clone(row.Ranges)
	return row, true
}
func cloneRows(rows []Row) []Row {
	out := slices.Clone(rows)
	for i := range out {
		out[i].Ranges = slices.Clone(out[i].Ranges)
	}
	return out
}

type Values struct {
	EmptyFocusKey                                                                                string
	ContextPath, ContextHint, ErrorDetail, Applied, Selection, EmptyTitle                        string
	NoRecordHover, NoRowHover                                                                    bool
	Scene, Token, SelectionToken                                                                 string
	ContextLine, SelectedRow, Files                                                              int
	Disabled, Loading, Ready, Stale, RecordsOpen, CanClearRecords                                bool
	Delivery                                                                                     Delivery
	Query, RecordFilter                                                                          Field
	Search, ClearQuery, RegexpControl, Records, Previous, Next, OpenResults, Retry, ClearRecords Control
	Error, ContextID, ContextTitle, ContextError, FileError                                      string
	ContextReady                                                                                 bool
	DetailsHidden                                                                                bool
}
type Delivery struct {
	Version uint64
	Row     int
}
type Field struct{ Key, Lifetime, Value, Label, Placeholder string }
type Control struct {
	Key, Label, Tooltip, Icon, Caption, Scope string
	Disabled, Selected                        bool
}
type Record struct {
	Key, Title, Detail, Tooltip string
	Replay, Star, Delete        Control
}
type MenuItem struct {
	Key, Label          string
	Disabled, Separator bool
	Children            []MenuItem
}
type Label struct{ Key, Text string }
type Icon struct {
	Name string
	SVG  *ui.SVG
}
type Style struct {
	WrapContext                bool
	HashLength                 int
	ContextFont                string
	ContextFontSize            float32
	MatchBackground, MatchText ui.Color
	InputBorder                ui.Color
	InputDecorated             bool
}
type ColumnWidth = tablecolumns.Width
type Reading struct {
	Version                   uint64
	LayoutVersion             uint64
	Position                  stdwidgets.ListPosition
	ContextX, ContextY, Split float32
	Order                     []string
	Widths                    []ColumnWidth
}
type Snapshot struct {
	values   Values
	style    Style
	document Document
	reading  Reading
	selected []int
	context  []Row
	records  []Record
	menu     []MenuItem
	labels   []Label
	icons    []Icon
}

func New(values Values, style Style, document Document, reading Reading, selected []int, context []Row, records []Record, menu []MenuItem, labels []Label, icons []Icon) Snapshot {
	return Snapshot{values, style, document, cloneReading(reading), slices.Clone(selected), cloneRows(context), slices.Clone(records), cloneMenu(menu), slices.Clone(labels), slices.Clone(icons)}
}
func (s Snapshot) Values() Values     { return s.values }
func (s Snapshot) Style() Style       { return s.style }
func (s Snapshot) Document() Document { return s.document }
func (s Snapshot) Reading() Reading   { return cloneReading(s.reading) }
func (s Snapshot) Selected() []int    { return slices.Clone(s.selected) }
func (s Snapshot) Context() []Row     { return cloneRows(s.context) }
func (s Snapshot) Records() []Record  { return slices.Clone(s.records) }
func (s Snapshot) Menu() []MenuItem   { return cloneMenu(s.menu) }
func (s Snapshot) Text(key string) string {
	for _, label := range s.labels {
		if label.Key == key {
			return label.Text
		}
	}
	return key
}
func (s Snapshot) Icon(key string) *ui.SVG {
	for _, icon := range s.icons {
		if icon.Name == key {
			return icon.SVG
		}
	}
	return nil
}
func cloneReading(v Reading) Reading {
	v.Order = slices.Clone(v.Order)
	v.Widths = slices.Clone(v.Widths)
	return v
}
func cloneMenu(items []MenuItem) []MenuItem {
	out := slices.Clone(items)
	for i := range out {
		out[i].Children = cloneMenu(out[i].Children)
	}
	return out
}

type Range struct {
	First, Last int
	Operation   string
}
type Selection struct {
	Projection, Base, Mode, Path, Source string
	Line, Cursor                         int
	Ranges                               []Range
}
type MenuSnapshot struct {
	scope, error string
	items        []MenuItem
}

func NewMenu(scope string, items []MenuItem, failure string) MenuSnapshot {
	return MenuSnapshot{scope, failure, cloneMenu(items)}
}
func (m MenuSnapshot) Scope() string     { return m.scope }
func (m MenuSnapshot) Error() string     { return m.error }
func (m MenuSnapshot) Items() []MenuItem { return cloneMenu(m.items) }
