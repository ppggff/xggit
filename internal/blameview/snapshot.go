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
type MenuItem struct {
	Key, Label          string
	Disabled, Separator bool
	Children            []MenuItem
}
type PersonMenu struct {
	Key   string
	Items []MenuItem
}
type Snapshot struct {
	values   Values
	options  Options
	document Document
	reading  Reading
	labels   []Label
	menus    []PersonMenu
}

func New(values Values, options Options, document Document, reading Reading, labels []Label, menus []PersonMenu) Snapshot {
	return Snapshot{values: values, options: options, document: document, reading: cloneReading(reading), labels: slices.Clone(labels), menus: cloneMenus(menus)}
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
func (s Snapshot) Menu(key string) []MenuItem {
	for _, menu := range s.menus {
		if menu.Key == key {
			return cloneMenu(menu.Items)
		}
	}
	return nil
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
func cloneMenus(menus []PersonMenu) []PersonMenu {
	out := slices.Clone(menus)
	for i := range out {
		out[i].Items = cloneMenu(menus[i].Items)
	}
	return out
}
