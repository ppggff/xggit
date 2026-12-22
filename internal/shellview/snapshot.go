// Package shellview contains detached root layout and repository chrome values.
package shellview

import (
	"github.com/egoist/mygo/ui"
	"slices"
)

type Control struct {
	Key, Label, Tooltip, Icon string
	Color                     ui.Color
	Disabled                  bool
}
type Repository struct {
	Key, Title, Location, Activate string
	Close                          Control
}
type Order struct {
	ID     string
	Recent bool
}
type Toolbar struct {
	ID      string
	Control Control
}
type MenuItem struct {
	Submenu   string
	Control   Control
	Separator bool
	Checked   bool
}
type Icon struct {
	Name string
	SVG  *ui.SVG
}
type Label struct{ Key, Text string }
type HeaderValues struct {
	Font                                         string
	FontSize                                     float32
	Scene, Token, Roster, Active                 string
	Width, Sidebar                               float32
	HasRepository, SidebarHidden, MenuDecorated  bool
	Background, SidebarBackground, MenuBorder    ui.Color
	Toggle, Close, Open, Navigate, Menu, Details Control
}
type Header struct {
	values       HeaderValues
	repositories []Repository
	order        []Order
	toolbar      []Toolbar
	openMenu     []MenuItem
	menu         []MenuItem
	icons        []Icon
	labels       []Label
}

func NewHeader(values HeaderValues, repositories []Repository, order []Order, toolbar []Toolbar, openMenu, menu []MenuItem, icons []Icon, labels []Label) Header {
	return Header{values: values, repositories: slices.Clone(repositories), order: slices.Clone(order), toolbar: slices.Clone(toolbar), openMenu: slices.Clone(openMenu), menu: slices.Clone(menu), icons: slices.Clone(icons), labels: slices.Clone(labels)}
}
func (h Header) Values() HeaderValues       { return h.values }
func (h Header) Repositories() []Repository { return slices.Clone(h.repositories) }
func (h Header) Order() []Order             { return slices.Clone(h.order) }
func (h Header) Toolbar(id string) Control {
	for _, item := range h.toolbar {
		if item.ID == id {
			return item.Control
		}
	}
	return Control{Disabled: true}
}
func (h Header) OpenMenu() []MenuItem { return slices.Clone(h.openMenu) }
func (h Header) Menu() []MenuItem     { return slices.Clone(h.menu) }
func (h Header) Icon(name string) *ui.SVG {
	for _, item := range h.icons {
		if item.Name == name {
			return item.SVG
		}
	}
	return nil
}
func (h Header) Text(key string) string {
	for _, item := range h.labels {
		if item.Key == key {
			return item.Text
		}
	}
	return key
}

type Notice struct {
	ID, Message, Date, Summary string
	Copy, Action               Control
	Failure                    bool
}

type Status struct {
	Background, HideProgress                                              Control
	Scene, Token, ProgressLabel, Title, Summary, Collapse                 string
	Unread, UnreadError                                                   bool
	HistoryLabel, EmptyLabel, DetailsLabel, HideDetailsLabel, DetailsText string
	ReadHistory, ClearRead, Cancel, Close                                 Control
	CloseIcon, BellIcon, DetailsClosedIcon, DetailsOpenIcon, CopyIcon     *ui.SVG
	Active                                                                Notice
	History                                                               []Notice
	Seconds                                                               float32
}
type Layout struct {
	UnavailableTitle, Hint, Path, Error       string
	Retry                                     Control
	Scene, Token                              string
	Sidebar                                   float32
	HasRepository, Unavailable, SidebarHidden bool
}
