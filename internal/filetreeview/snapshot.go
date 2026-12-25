// Package filetreeview contains detached values for the file tree surface.
package filetreeview

import (
	"maps"
	"slices"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

type IntentKind uint8

const (
	Input IntentKind = iota + 1
	Submit
	ControlAction
	MenuAction
	SelectFile
	Expand
)

type Control struct {
	Key, Label, Tooltip, Icon string
	Disabled, Selected        bool
}
type MenuItem struct {
	Key, Label                   string
	Disabled, Checked, Separator bool
	Children                     []MenuItem
}
type Field struct{ Key, Lifetime, Value, Label, Placeholder, Short, Minimal, Tooltip string }
type Stats struct {
	Known, Binary  bool
	Added, Deleted int
}
type Node struct {
	Key, Label, Tooltip, Icon, PathHint                                                                  string
	Folder, ShowStats                                                                                    bool
	Children                                                                                             []string
	Status, StatusTooltip                                                                                string
	StatusColor, SelectedStatusColor, AddedColor, SelectedAddedColor, DeletedColor, SelectedDeletedColor ui.Color
	Stats                                                                                                Stats
}
type ColumnWidth = tablecolumns.Width
type Reading struct {
	Installed                             bool
	Version, ColumnsVersion, RevealSerial uint64
	Position                              stdwidgets.ListPosition
	Anchor, Rows                          string
	ColumnOrder                           []string
	ColumnWidths                          []ColumnWidth
}
type Expansion struct {
	Target              string
	Expanded, Recursive bool
}
type Values struct {
	NoRowHover                                                           bool
	Scene, Token, TargetKey, SelectionToken, CurrentPath                 string
	Input                                                                Field
	Loading, Directory, TreeMode, Whole, Flat, Collapsed, PendingRestore bool
	Expanded                                                             []string
	Reading                                                              Reading
	Clear, Scope, Toggle, Retry                                          Control
	Arrange                                                              []MenuItem
	Error, FilterHint, AddedWidest, DeletedWidest, StatisticsHint        string
}
type Style struct {
	Font                                  string
	FontSize                              float32
	InputDecorated, MenuDecorated         bool
	InputBorder, MenuBorder, SelectedIcon ui.Color
}
type Icon struct {
	Name  string
	Image *ui.SVG
	Color ui.Color
}
type Snapshot struct {
	values Values
	roots  []string
	nodes  map[string]Node
	style  Style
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
func cloneReading(v Reading) Reading {
	v.ColumnOrder = slices.Clone(v.ColumnOrder)
	v.ColumnWidths = slices.Clone(v.ColumnWidths)
	return v
}
func cloneValues(v Values) Values {
	v.Expanded = slices.Clone(v.Expanded)
	v.Arrange = cloneMenu(v.Arrange)
	v.Reading = cloneReading(v.Reading)
	return v
}
func cloneNode(v Node) Node {
	v.Children = slices.Clone(v.Children)
	return v
}
func New(values Values, roots []string, nodes []Node, style Style, icons []Icon, labels map[string]string) Snapshot {
	copied := make(map[string]Node, len(nodes))
	for _, node := range nodes {
		copied[node.Key] = cloneNode(node)
	}
	return Snapshot{roots: slices.Clone(roots), nodes: copied}.Reframe(values, style, icons, labels)
}

// Reframe updates the controls and reading pose. Roots and nodes are owned
// by Snapshot and can be shared with an earlier frame.
func (s Snapshot) Reframe(values Values, style Style, icons []Icon, labels map[string]string) Snapshot {
	s.values, s.style = cloneValues(values), style
	s.icons, s.labels = slices.Clone(icons), maps.Clone(labels)
	return s
}
func (s Snapshot) Values() Values               { return cloneValues(s.values) }
func (s Snapshot) Roots() []string              { return slices.Clone(s.roots) }
func (s Snapshot) Node(key string) (Node, bool) { node, ok := s.nodes[key]; return cloneNode(node), ok }
func (s Snapshot) Children(key string) []string {
	node, ok := s.nodes[key]
	if !ok || !node.Folder {
		return nil
	}
	return append([]string{}, node.Children...)
}
func (s Snapshot) Keys() []string {
	keys := slices.Collect(maps.Keys(s.nodes))
	slices.Sort(keys)
	return keys
}
func (s Snapshot) Style() Style { return s.style }
func (s Snapshot) Icon(name string) Icon {
	for _, icon := range s.icons {
		if icon.Name == name {
			return icon
		}
	}
	return Icon{}
}
func (s Snapshot) Text(key string) string {
	if text := s.labels[key]; text != "" {
		return text
	}
	return key
}
