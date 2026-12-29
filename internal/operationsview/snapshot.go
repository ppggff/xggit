// Package operationsview carries detached presentation values, never the
// operation Store, records, raw receipts, sessions or inverse payloads.
package operationsview

import (
	"maps"
	"slices"
	"xggit/internal/stdwidgets"

	"github.com/egoist/mygo/ui"
)

// FilterKey names the same mounted field in a frame, its report and undo scope.
const FilterKey = "operations/filter"

type ActionKind uint8

const (
	Filter ActionKind = iota + 1
	ResetFilters
	Clear
	Close
	Select
	Undo
	Redo
	Diagnostics
	Copy
	Inspect
	Receipts
)

type Reading struct {
	Position stdwidgets.ListPosition
	Version  uint64
}
type Inverse struct {
	Label, Reason, Token, Identity string
	Enabled                        bool
}
type Task struct{ Key, Label string }
type Row struct {
	ID, Label, Started, Kind, Target, DetailTarget, Repository, Duration, Status       string
	Expanded, HasTasks, HasCommand, HasReceipts, Untracked, TaskOverflow, StateOmitted bool
	Command, Arguments, ReceiptsLabel, Omitted, Before, After, AfterLabel              string
	Color                                                                              ui.Color
	Tasks                                                                              []Task
}
type Values struct {
	Owner, ClearLabel, ConfirmLabel                                        string
	Filtered                                                               bool
	NoRowHover                                                             bool
	Scene, Token, Query, QueryLifetime, Result, ResultLabel, Notice, Count string
	Open, RepoOnly, Recording, SaveFailure, Running                        bool
	Reading                                                                Reading
	Undo, Redo                                                             Inverse
	MenuDecorated, InputDecorated                                          bool
	MenuBorder, InputBorder                                                ui.Color
}
type Icon struct {
	Name  string
	Image *ui.SVG
	Color ui.Color
}
type Snapshot struct {
	values Values
	rows   []Row
	icons  []Icon
	labels map[string]string
}

func cloneRows(rows []Row) []Row {
	rows = slices.Clone(rows)
	for i := range rows {
		rows[i].Tasks = slices.Clone(rows[i].Tasks)
	}
	return rows
}
func New(values Values, rows []Row, icons []Icon, labels map[string]string) Snapshot {
	return Snapshot{values: values, rows: cloneRows(rows), icons: slices.Clone(icons), labels: maps.Clone(labels)}
}
func (s Snapshot) Values() Values { return s.values }
func (s Snapshot) Rows() []Row    { return cloneRows(s.rows) }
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
