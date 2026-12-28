package blameview

import (
	"slices"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type Delivery struct {
	Version uint64
	Row     int
}
type Values struct {
	NoRowHover                                    bool
	Scene, Token, ProjectionToken, SelectionToken string
	Selected                                      int
	Disabled, Ready                               bool
	PreviousDisabled, NextDisabled, OpenDisabled  bool
	Delivery                                      Delivery
}
type Options struct {
	Wrap                bool
	Font                string
	FontSize            float32
	TabSize, HashLength int
	ShowWhitespace      bool
	Theme               editor.Theme
	UpIcon, DownIcon    *ui.SVG
}
type Reading struct {
	Version       uint64
	LayoutVersion uint64
	Position      stdwidgets.ListPosition
	Order         []string
	Widths        []ColumnWidth
}
type ColumnWidth = tablecolumns.Width
type Label struct{ Key, Text string }
type Choice struct {
	Row             int
	Role, OID, Slot string
}
type MenuItem struct {
	Key                 Choice
	Label               string
	Disabled, Separator bool
	Children            []MenuItem
}

// These keys identify menu slots within a single frame. They never name
// commands, and are not written to the workspace.
const (
	SearchHere  = "here"
	SearchApart = "apart"
	CopyName    = "name"
	CopyEmail   = "email"
)

type Snapshot struct {
	values   Values
	options  Options
	document Document
	reading  Reading
	labels   []Label
	menu     []MenuItem
}

func New(values Values, options Options, document Document, reading Reading, labels []Label, menu []MenuItem) Snapshot {
	return Snapshot{values: values, options: options, document: document, reading: cloneReading(reading), labels: slices.Clone(labels), menu: cloneMenu(menu)}
}
func (s Snapshot) Values() Values     { return s.values }
func (s Snapshot) Options() Options   { return s.options }
func (s Snapshot) Document() Document { return s.document }
func (s Snapshot) Reading() Reading   { return cloneReading(s.reading) }
func (s Snapshot) Text(key string) string {
	for _, label := range s.labels {
		if label.Key == key {
			return label.Text
		}
	}
	return key
}
func (s Snapshot) Menu(row int, role string) []MenuItem {
	p, ok := s.document.person(row, role)
	if !ok {
		return nil
	}
	items := cloneMenu(s.menu)
	for i, item := range items {
		switch item.Key.Slot {
		case SearchApart:
			items[i].Disabled = p.NoSearch
		case CopyName:
			items[i].Disabled = p.Name == ""
		case CopyEmail:
			items[i].Disabled = p.Email == ""
		}
		if !item.Separator {
			items[i].Key = Choice{Row: row, Role: role, OID: p.OID, Slot: item.Key.Slot}
		}
	}
	return items
}

// Resolve checks the exact choice offered for this identity on this frame.
// An arbitrary row from the same commit cannot take its place.
func (s Snapshot) Resolve(key Choice) (Person, bool) {
	for _, item := range s.Menu(key.Row, key.Role) {
		if item.Key == key && !item.Disabled && !item.Separator {
			return s.document.person(key.Row, key.Role)
		}
	}
	return Person{}, false
}

func cloneReading(reading Reading) Reading {
	reading.Order = slices.Clone(reading.Order)
	reading.Widths = slices.Clone(reading.Widths)
	return reading
}
func cloneMenu(items []MenuItem) []MenuItem {
	out := slices.Clone(items)
	for i := range out {
		out[i].Children = cloneMenu(items[i].Children)
	}
	return out
}
