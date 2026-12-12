// Package themeview contains detached presentation values for the theme editor.
package themeview

import (
	"github.com/egoist/mygo/ui"
	"maps"
	"slices"
)

type ActionKind uint8

const (
	Edit ActionKind = iota + 1
	Filter
	Group
	SelectRole
	MoveRole
	SearchSubmit
	Preview
	Reset
	Cancel
	Save
	Duplicate
	OpenSaved
	Import
	Export
	Delete
	CancelJob
)

type Choice struct {
	ID, Label       string
	Saved, Selected bool
}
type Row struct {
	ID, Label, Hex     string
	Color              ui.Color
	Modified, Selected bool
}
type Reading struct {
	X, Y    float32
	Version uint64
}
type Job struct {
	Identity, Label, Error, Detail string
	Busy, CanCancel                bool
}
type Palette struct {
	Dark                                                                                                                                         bool
	Background, Surface, SurfaceHover, SurfacePressed, Border, Text, TextMuted, Accent, AccentHover, AccentPressed, AccentText, Focus, Selection ui.Color
	Radius, Spacing, FontSize                                                                                                                    float32
}

type Values struct {
	SampleText, SampleBackground                                             ui.Color
	Scene, Token, Name, Query, Hex, NameLifetime, QueryLifetime, HexLifetime string
	Role, RoleLabel, GroupLabel, BaseLabel, Error, Warning, DraftID          string
	Open, Preview, ModifiedOnly, Busy, TransferBusy, CanSave                 bool
	FocusHex                                                                 uint64
	Reading                                                                  Reading
	Safe                                                                     Palette
	MenuDecorated, InputDecorated                                            bool
	MenuBorder, InputBorder                                                  ui.Color
	Job                                                                      Job
}
type Snapshot struct {
	values         Values
	rows           []Row
	themes, groups []Choice
	labels         map[string]string
}

func New(values Values, rows []Row, themes, groups []Choice, labels map[string]string) Snapshot {
	return Snapshot{values: values, rows: slices.Clone(rows), themes: slices.Clone(themes), groups: slices.Clone(groups), labels: maps.Clone(labels)}
}
func (s Snapshot) Values() Values   { return s.values }
func (s Snapshot) Rows() []Row      { return slices.Clone(s.rows) }
func (s Snapshot) Themes() []Choice { return slices.Clone(s.themes) }
func (s Snapshot) Groups() []Choice { return slices.Clone(s.groups) }
func (s Snapshot) Text(key string) string {
	if value, ok := s.labels[key]; ok {
		return value
	}
	return key
}
