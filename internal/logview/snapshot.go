// Package logview is the immutable rendering projection for the log console.
// Diagnostic records/stores, business state and execution requests stay in Core.
package logview

import (
	"maps"
	"slices"
	"xggit/internal/stdreader"
	"xggit/internal/stdwidgets"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// QueryKey names the same mounted field in a frame, its report and undo scope.
const QueryKey = "diagnostic/query"

type ActionKind uint8

const (
	Filter ActionKind = iota + 1
	Refresh
	Close
	OpenCommands
	Copy
	Export
	Clean
	OpenSettings
	Follow
	ClearAssociation
	ClearFilters
	OpenOperations
	SelectRecord
	SelectTask
	CloseDetail
	Section
	Wrap
	Reader
	Cancel
)

type Choice struct {
	Value, Label string
	Disabled     bool
}
type FilterField struct {
	Name, Value, Label, Accessible string
	Width                          float32
	Grow                           bool
	Choices                        []Choice
}
type Row struct {
	Key, Label, Time, Level, ID, Title, Repository, Duration, Status, StatusTip string
	Task                                                                        bool
	Color                                                                       ui.Color
}
type Icon struct {
	Name  string
	Image *ui.SVG
	Color ui.Color
}
type Style struct {
	MenuDecorated, InputDecorated bool
	MenuBorder, InputBorder       ui.Color
}
type Values struct {
	Filtered                                                         bool
	NoRowHover                                                       bool
	Scene, Token, Query, QueryLifetime, Status, Warning, Association string
	Open, FromOperations, Follow, Following, ReadBusy, ExportBusy    bool
	ConsoleVersion, FollowEpoch                                      uint64
	ListPosition                                                     stdwidgets.ListPosition
	ListAnchor                                                       string
	RestorePending                                                   bool
	Style                                                            Style
}
type Detail struct {
	EmptyBody                                                                                                bool
	Scene, Token, Key, Section, Note, Summary, Level, ReaderToken, ReaderSource, FocusKind, FindKey, GoToKey string
	Open, Loaded, HasOutput, Wrap, ExportBusy                                                                bool
	Color                                                                                                    ui.Color
	ReaderVersion, FocusSerial, BodyFocusSerial                                                              uint64
	Reveal                                                                                                   bool
}
type Body struct {
	Text    string
	Reading stdreader.ReadingState
	Theme   editor.Theme
}
type Snapshot struct {
	values  Values
	detail  Detail
	body    Body
	rows    []Row
	filters []FilterField
	icons   []Icon
	labels  map[string]string
}

func cloneReading(value stdreader.ReadingState) stdreader.ReadingState {
	value.Selections = slices.Clone(value.Selections)
	value.FindScope = slices.Clone(value.FindScope)
	value.Folds = slices.Clone(value.Folds)
	if value.GoToOrigin != nil {
		origin := *value.GoToOrigin
		value.GoToOrigin = &origin
	}
	return value
}
func cloneFilters(filters []FilterField) []FilterField {
	filters = slices.Clone(filters)
	for i := range filters {
		filters[i].Choices = slices.Clone(filters[i].Choices)
	}
	return filters
}
func New(values Values, detail Detail, body Body, rows []Row, filters []FilterField, icons []Icon, labels map[string]string) Snapshot {
	body.Reading = cloneReading(body.Reading)
	return Snapshot{values: values, detail: detail, body: body, rows: slices.Clone(rows), filters: cloneFilters(filters), icons: slices.Clone(icons), labels: maps.Clone(labels)}
}
func (s Snapshot) Values() Values { return s.values }
func (s Snapshot) Detail() Detail { return s.detail }
func (s Snapshot) Body() Body {
	value := s.body
	value.Reading = cloneReading(value.Reading)
	return value
}
func (s Snapshot) Rows() []Row            { return slices.Clone(s.rows) }
func (s Snapshot) Filters() []FilterField { return cloneFilters(s.filters) }
func (s Snapshot) Icon(name string) Icon {
	for _, icon := range s.icons {
		if icon.Name == name {
			return icon
		}
	}
	return Icon{}
}
func (s Snapshot) Text(key string) string {
	if text, ok := s.labels[key]; ok {
		return text
	}
	return key
}
