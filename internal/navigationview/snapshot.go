// Package navigationview describes detached sidebar and quick-navigation UI.
package navigationview

import (
	"maps"
	"math"
	"slices"
	"xggit/internal/stdwidgets"

	"github.com/egoist/mygo/ui"
)

type ActionKind uint8

const (
	Close ActionKind = iota + 1
	Input
	Category
	Select
	Submit
	Activate
	Navigate
	Preference
	Expand
	MenuAction
	Load
	Cancel
	Commands
	SidebarMenu
	SidebarQuick
)

type Choice struct{ ID, Label string }
type MenuItem struct {
	Key, Label                   string
	Disabled, Checked, Separator bool
	Children                     []MenuItem
}
type SidebarSlot int

const (
	SidebarFavorite SidebarSlot = iota
	SidebarVisibility
	SidebarSelection
	SidebarSlotCount
)

type QuickAction struct {
	Key, Text, Label string
	Slot             SidebarSlot
}
type SidebarMarker struct {
	Text, Label, Tooltip string
}
type SidebarRow struct {
	LabelFocus                                                                int
	Key, NativeKey, Label, LabelHead, LabelTail, Tooltip, Icon, ContextMarker string
	Depth                                                                     int
	Header, Folder, Reference, Closed, CustomOrder                            bool
	Markers                                                                   [SidebarSlotCount]SidebarMarker
}
type Candidate struct {
	Summary, ActionHint                                          string
	ID, Key, Title, Subtitle, Description, KindLabel, Icon, Mark string
	Disabled, Recent, ShowKind                                   bool
	Highlight                                                    []int
	// Lead counts the characters of a short commit ID at the start of Title.
	Lead int
	Menu []MenuItem
}
type Reading struct {
	Position stdwidgets.ListPosition
	Version  uint64
}

// Valid reports whether r is a place in the list of that version.
func (r Reading) Valid(version uint64) bool {
	p := r.Position
	return r.Version == version && p.Row >= 0 && p.Offset >= 0 && !math.IsNaN(p.Offset) && !math.IsInf(p.Offset, 0)
}

type Sidebar struct {
	FoldersFirst                                                                    bool
	Font                                                                            string
	FontSize                                                                        float32
	NoRowHover                                                                      bool
	Scene, Token, RepositoryLabel, RepositoryTip, Filter, FilterKey, FilterLifetime string
	Sort, Mode, ScopeLabel, ScopeTip, Empty                                         string
	Sorts, Modes                                                                    []Choice
	Rows                                                                            []SidebarRow
	Errors                                                                          []string
	Cursor                                                                          int
	CursorIsFallback                                                                bool
	AllClosed                                                                       bool
	Reading                                                                         Reading
	RevealIndex                                                                     int
	RevealSerial                                                                    uint64
}
type Navigator struct {
	NoRowHover                                                                      bool
	Scene, Token, Query, QueryLifetime, Category, Context, ContextTip, Error, Count string
	Open                                                                            bool
	Categories                                                                      []Choice
	Rows                                                                            []Candidate
	Selected                                                                        int
	FocusSerial, RevealSerial                                                       uint64
	RevealIndex                                                                     int
	Reading                                                                         Reading
}
type FileRow struct {
	Hint                     string
	Path, Key, Head, Tail    string
	HeadMatches, TailMatches []int
}
type FilePicker struct {
	NoRowHover                                                                                                            bool
	Scene, Token, TargetKey, RevisionDraft, RevisionLifetime, Query, QueryLifetime, Kind, Status, ResolvedRevision, Error string
	Open, Loaded, Loading, CommandsOpen, FocusQuery, FocusRevision                                                        bool
	Selected, Matched, PathCount                                                                                          int
	Rows                                                                                                                  []FileRow
	Reading                                                                                                               Reading
	RevealIndex                                                                                                           int
	RevealSerial, FocusSerial                                                                                             uint64
}
type Style struct {
	InputDecorated, MenuDecorated                                            bool
	InputBorder, MenuBorder, SidebarBackground, Highlight, SelectedHighlight ui.Color
}
type Icon struct {
	Name  string
	Image *ui.SVG
	Color ui.Color
}
type Values struct {
	Sidebar    Sidebar
	Navigator  Navigator
	FilePicker FilePicker
	Style      Style
}
type Snapshot struct {
	values Values
	icons  []Icon
	labels map[string]string
}

func cloneMenu(items []MenuItem) []MenuItem {
	items = slices.Clone(items)
	for i := range items {
		items[i].Children = cloneMenu(items[i].Children)
	}
	return items
}
func cloneValues(v Values) Values {
	s, n := &v.Sidebar, &v.Navigator
	s.Sorts = slices.Clone(s.Sorts)
	s.Modes = slices.Clone(s.Modes)
	s.Errors = slices.Clone(s.Errors)
	s.Rows = slices.Clone(s.Rows)
	n.Categories = slices.Clone(n.Categories)
	n.Rows = slices.Clone(n.Rows)
	for i := range n.Rows {
		n.Rows[i].Highlight = slices.Clone(n.Rows[i].Highlight)
		n.Rows[i].Menu = cloneMenu(n.Rows[i].Menu)
	}
	f := &v.FilePicker
	f.Rows = slices.Clone(f.Rows)
	for i := range f.Rows {
		f.Rows[i].HeadMatches = slices.Clone(f.Rows[i].HeadMatches)
		f.Rows[i].TailMatches = slices.Clone(f.Rows[i].TailMatches)
	}
	return v
}
func New(v Values, icons []Icon, labels map[string]string) Snapshot {
	return Snapshot{cloneValues(v), slices.Clone(icons), maps.Clone(labels)}
}
func (s Snapshot) Values() Values { return cloneValues(s.values) }

// SidebarInfo returns the presentation fields and total row count.
// The list asks for individual rows so a frame does not copy invisible rows.
func (s Snapshot) SidebarInfo() (Sidebar, int) {
	sidebar := s.values.Sidebar
	count := len(sidebar.Rows)
	sidebar.Rows = nil
	return cloneValues(Values{Sidebar: sidebar}).Sidebar, count
}

// SidebarRow and Style contain only values, including the fixed marker slots.
func (s Snapshot) SidebarRow(index int) SidebarRow { return s.values.Sidebar.Rows[index] }
func (s Snapshot) Style() Style                    { return s.values.Style }

// SidebarRows is immutable. Only a detached snapshot can produce it.
// Reframing shares the backing array without exposing it or retaining
// the old scene's other values, styles, labels or icons.
type SidebarRows struct{ rows []SidebarRow }

func (s Snapshot) SidebarRows() SidebarRows { return SidebarRows{rows: s.values.Sidebar.Rows} }
func (s Snapshot) WithSidebarRows(rows SidebarRows) Snapshot {
	s.values.Sidebar.Rows = rows.rows
	return s
}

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
