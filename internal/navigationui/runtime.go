// Package navigationui owns native sidebar/quick-navigation components. It
// receives values and emits finite intentions, never business owners or IO.
package navigationui

import "xggit/internal/stdwidgets"

import (
	"github.com/egoist/mygo/ui"
	"xggit/internal/navigationcommand"
	"xggit/internal/navigationview"
	"xggit/internal/viewui"
)

type Action struct {
	Kind                                                 navigationview.ActionKind
	Scene, Token, Target, Name, Value, Direction, Source string
	Enabled                                              bool
	SidebarTarget                                        navigationcommand.Target
	Scope                                                string
}
type Input struct {
	Key     string
	Element ui.Element
}
type Report struct {
	Actions              []Action
	Inputs               []Input
	Scene                string
	Reading              navigationview.Reading
	FocusConsumed        uint64
	Focused, FocusWithin bool
}
type nativePane struct {
	focused, focusWithin               bool
	frame                              navigationview.Snapshot
	list                               ui.ListState
	anchor                             stdwidgets.ListAnchor
	scene                              string
	version, revealSerial, focusSerial uint64
	report                             Report
	focus                              viewui.FocusGroup
	composing, submit                  bool
	categoryOpen, categoryFocus        bool
	categoryFilter                     string
	categoryRow                        int
	revisionComposing, queryComposing  bool
	actionFocus                        string
	sidebarMenuScope                   string
	submitRole                         string
}
type Runtime struct{ sidebar, navigator, filePicker nativePane }

func New() *Runtime                 { return &Runtime{} }
func (p *nativePane) drain() Report { report := p.report; p.report = Report{}; return report }
func (p *nativePane) action(base Action, kind navigationview.ActionKind, name, value, target, direction, source string, enabled bool) {
	base.Kind, base.Name, base.Value, base.Target, base.Direction, base.Source, base.Enabled = kind, name, value, target, direction, source, enabled
	p.report.Actions = append(p.report.Actions, base)
}
func (p *nativePane) icon(c *ui.Context, name string) ui.Element {
	icon := p.frame.Icon(name)
	return ui.Icon(c, icon.Image).TextColor(icon.Color)
}
func (p *nativePane) button(c *ui.Context, key, icon, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Role(ui.RoleButton).Label(label).Tooltip(label).Size(26, 24).Shrink(0).Radius(3)
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	return b.Children(func() { p.icon(c, icon).Size(14, 14) })
}
func (p *nativePane) choice(c *ui.Context, key, label, selected string, choices []navigationview.Choice, base Action) ui.Element {
	text := selected
	for _, choice := range choices {
		if choice.ID == selected {
			text = choice.Label
		}
	}
	if base.Name == "mode" {
		text = p.frame.Text("侧栏：") + text
	}
	b := ui.MenuButton(c.Key(key), text, func(menu *ui.Menu) {
		for _, choice := range choices {
			if menu.Item(choice.Label).Checked(choice.ID == selected).Chosen() {
				action := base
				action.Value, action.Source = choice.ID, "menu"
				p.report.Actions = append(p.report.Actions, action)
			}
		}
	}).Height(24).Padding(2, 7).Gap(4).AlignItems(ui.Center).Label(label)
	style := p.frame.Values().Style
	if style.MenuDecorated {
		b.Border(1, style.MenuBorder)
	}
	return b
}
func (p *nativePane) mount(scene string, reading navigationview.Reading, reveal uint64, index int) {
	if p.scene != scene {
		p.composing, p.submit = false, false
		p.categoryOpen, p.categoryFocus = false, false
		p.revisionComposing, p.queryComposing = false, false
		p.focusSerial, p.revealSerial = 0, 0
		p.actionFocus = ""
		p.sidebarMenuScope = ""
		p.submitRole = ""
	}
	if p.scene != scene || p.version != reading.Version {
		p.list = ui.ListState{}
		p.anchor = stdwidgets.ListAnchor{}
		p.anchor.Restore(&p.list, reading.Position)
		p.version = reading.Version
	}
	p.scene = scene
	if reveal != p.revealSerial {
		p.anchor = stdwidgets.ListAnchor{}
		p.list.ScrollTo(index, ui.Center)
		p.revealSerial = reveal
	}
}
func (r *Runtime) Release(scene string) {
	if r == nil || scene == "" {
		return
	}
	if r.sidebar.scene == scene {
		r.sidebar = nativePane{}
	}
	if r.filePicker.scene == scene {
		r.filePicker = nativePane{}
	}
	if r.navigator.scene == scene {
		r.navigator = nativePane{}
	}
}
func (r *Runtime) SidebarFocus(c *ui.Context, scene string) bool {
	return r != nil && r.sidebar.scene == scene && r.sidebar.list.Focus(c)
}
func (r *Runtime) SidebarReading(scene string) (Report, bool) {
	if r == nil || r.sidebar.scene != scene {
		return Report{}, false
	}
	return Report{Scene: scene, Reading: navigationview.Reading{Position: r.sidebar.anchor.Position(), Version: r.sidebar.version}, Focused: r.sidebar.focused, FocusWithin: r.sidebar.focusWithin}, true
}

func (r *Runtime) FilePickerReading(scene string) (Report, bool) {
	if r == nil || r.filePicker.scene != scene {
		return Report{}, false
	}
	return Report{Scene: scene, Reading: navigationview.Reading{Position: r.filePicker.anchor.Position(), Version: r.filePicker.version}}, true
}
