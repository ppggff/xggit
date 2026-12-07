package navigationui

import (
	"github.com/egoist/mygo/ui"
	"xggit/internal/navigationcommand"
	"xggit/internal/navigationview"
)

// Menu only handles native menu presentation; keys resolve to original
// requests in Core. Nested callbacks capture detached immutable menu values.
func Menu(menu *ui.Menu, items []navigationview.MenuItem, base Action) []Action {
	var actions []Action
	for _, item := range items {
		if item.Separator {
			menu.Separator()
			continue
		}
		if len(item.Children) > 0 {
			menu.Submenu(item.Label, func(child *ui.Menu) { actions = append(actions, Menu(child, item.Children, base)...) })
			continue
		}
		if menu.Item(item.Label).Disabled(item.Disabled).Checked(item.Checked).Chosen() {
			action := base
			action.Kind, action.Target, action.Source = navigationview.MenuAction, item.Key, "menu"
			actions = append(actions, action)
		}
	}
	return actions
}
func (p *nativePane) sidebarMenu(menu *ui.Menu, commands navigationcommand.Sidebar, target navigationcommand.Target, base Action) {
	fresh := commands.Menu(target)
	choices := Menu(menu, fresh.Items, base)
	if len(choices) == 0 {
		p.sidebarMenuScope = fresh.Scope
		return
	}
	scope := p.sidebarMenuScope
	p.sidebarMenuScope = ""
	if scope == "" || scope != fresh.Scope {
		return
	}
	for _, choice := range choices {
		choice.Kind, choice.SidebarTarget, choice.Scope = navigationview.SidebarMenu, target, scope
		p.report.Actions = append(p.report.Actions, choice)
	}
}

func (p *nativePane) scopeMenu(c *ui.Context, key, label string, commands navigationcommand.Sidebar, base Action) ui.Element {
	b := ui.ButtonBase(c.Key(key)).FillWidth().MinWidth(0).Padding(4, 6).Radius(3).Menu(func(menu *ui.Menu) {
		p.sidebarMenu(menu, commands, navigationcommand.Target{Area: "scope"}, base)
	})
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() {
		ui.Text(c, label).SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Shrink(1).FontSize(11)
		p.icon(c, "down").Size(10, 10)
	})
	style := p.frame.Values().Style
	if style.MenuDecorated {
		b.Border(1, style.MenuBorder)
	}
	return b
}
