// Package updatesview carries detached update presentation, without manager,
// candidate capability, transaction, download progress or execution services.
package updatesview

import (
	"github.com/egoist/mygo/ui"
	"maps"
	"slices"
)

type ActionKind uint8

const (
	Close ActionKind = iota + 1
	Check
	Install
	Cancel
	Reveal
	Restart
	OpenProject
	OpenReleases
)

type Section uint8

const (
	Status Section = iota + 1
	Errors
	Recovery
)

type Line struct {
	Section                    Section
	Text                       string
	Danger, Muted, Bold, Small bool
}
type Button struct {
	Kind               ActionKind
	Key, Label, Reason string
	Primary            bool
}
type Link struct {
	Kind       ActionKind
	Key, Label string
}
type Values struct {
	LinkText                                                      ui.Color
	BuildLabel                                                    string
	Scene, Token, Version, Feed, Notes, NotesNotice, ProgressText string
	Title, NotesTitle                                             string
	NotesRevision                                                 uint64
	Open, Busy, ShowProgress                                      bool
	Width                                                         float32
	Progress                                                      float64
	Cancel, Reveal, Check, Primary                                Button
	Project, Releases                                             Link
	PrimaryDecorated                                              bool
	PrimaryBackground, PrimaryHover, PrimaryPressed, PrimaryText  ui.Color
}
type Snapshot struct {
	values Values
	lines  []Line
	labels map[string]string
}

func New(values Values, lines []Line, labels map[string]string) Snapshot {
	return Snapshot{values: values, lines: slices.Clone(lines), labels: maps.Clone(labels)}
}
func (s Snapshot) Values() Values { return s.values }
func (s Snapshot) Lines() []Line  { return slices.Clone(s.lines) }
func (s Snapshot) Text(key string) string {
	if text, ok := s.labels[key]; ok {
		return text
	}
	return key
}
