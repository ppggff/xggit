package navigationui

import (
	"github.com/egoist/mygo/ui"
	"xggit/internal/navigationcommand"
	"xggit/internal/navigationview"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewui"
)

const sidebarActionSize = 16

func (p *nativePane) sidebarActions(c *ui.Context, item navigationview.SidebarRow, target navigationcommand.Target, base Action, visible []navigationview.QuickAction) {
	var actions [navigationview.SidebarSlotCount]navigationview.QuickAction
	for _, action := range visible {
		actions[action.Slot] = action
	}
	drawGlyph := func(text string) {
		if text == "eye" || text == "eye-off" {
			p.icon(c, text).Size(sidebarActionSize, sidebarActionSize).TextColor(c.Theme().TextMuted)
			return
		}
		ui.Text(c, text).FontSize(10).FontWeight(400).TextColor(c.Theme().TextMuted)
	}
	focused := false
	slots := [navigationview.SidebarSlotCount]string{
		navigationview.SidebarFavorite: "favorite", navigationview.SidebarVisibility: "visibility", navigationview.SidebarSelection: "selection",
	}
	for slot, action := range actions {
		key := item.NativeKey + ":action:" + slots[slot]
		if action.Key == "" {
			marker := item.Markers[slot]
			cell := ui.Row(c.Key(key)).Size(sidebarActionSize, sidebarActionSize).Shrink(0).AlignItems(ui.Center).Justify(ui.Center)
			if marker.Text != "" {
				cell.Role(ui.RoleImage).Label(marker.Label).Tooltip(marker.Tooltip).Children(func() {
					drawGlyph(marker.Text)
				})
			}
			continue
		}
		b := ui.ButtonBase(c.Key(key)).Role(ui.RoleButton).Label(action.Label).Tooltip(action.Label).
			Size(sidebarActionSize, sidebarActionSize).Shrink(0).Padding(0).AlignItems(ui.Center).Justify(ui.Center).Radius(3)
		b = p.focus.Bind(c, b, key, true)
		focused = focused || b.FocusVisible()
		if b.Hovered() || b.FocusVisible() {
			b.Background(c.Theme().SurfaceHover)
		}
		b.Children(func() { drawGlyph(action.Text) })
		if stdwidgets.GuardedClick(b, base.Token+":"+action.Key, true) {
			choice := base
			choice.Kind, choice.Target, choice.Source, choice.SidebarTarget = navigationview.SidebarQuick, action.Key, "button", target
			p.report.Actions = append(p.report.Actions, choice)
		}
	}
	if focused {
		p.actionFocus = item.Key
	} else if p.actionFocus == item.Key {
		p.actionFocus = ""
	}
}

func (r *Runtime) Sidebar(c *ui.Context, frame navigationview.Snapshot, commands navigationcommand.Sidebar) Report {
	p := &r.sidebar
	p.frame = frame
	s, count := frame.SidebarInfo()
	style := frame.Style()
	p.mount(s.Scene, s.Reading, s.RevealSerial, s.RevealIndex)
	p.focus.Begin(c, s.Scene)
	defer p.focus.End()
	base := Action{Scene: s.Scene, Token: s.Token}
	c = c.Key(s.Scene)
	area := ui.Column(c).Fill().Padding(4).Gap(2).Background(style.SidebarBackground)
	area.ContextMenu(func(menu *ui.Menu) { p.sidebarMenu(menu, commands, navigationcommand.Target{Area: "layout"}, base) })
	area.Children(func() {
		for _, err := range s.Errors {
			if err != "" {
				ui.Text(c, err).SingleLine().Ellipsis("…").FillWidth().TextColor(c.Theme().Danger).Padding(5).Tooltip(err)
			}
		}
		viewui.Typeface(ui.Text(c, s.RepositoryLabel).FontSize(11), s.Font, s.FontSize).SingleLine().Tooltip(s.RepositoryTip).Padding(3, 2)
		ui.Row(c).FillWidth().Gap(4).Children(func() {
			field := ui.Row(c).MinWidth(0).Grow(1).Height(max(24, s.FontSize+8)).AlignItems(ui.Center).Radius(c.Theme().Radius).Background(c.Theme().Surface).Border(1, c.Theme().Border)
			if style.InputDecorated {
				field.Border(1, style.InputBorder)
			}
			field.Children(func() {
				edit := viewui.TextInput(c, s.FilterKey, s.FilterLifetime, s.Filter, viewui.TextDecoration{})
				input := viewui.Typeface(edit.Element, s.Font, s.FontSize).Height(max(22, s.FontSize+6)).Radius(0).Border(0, c.Theme().Border).MinWidth(0).Grow(1).Placeholder(frame.Text("过滤侧栏名称…")).Label(frame.Text("侧边栏过滤"))
				if input.FocusVisible() {
					field.Border(1, c.Theme().Focus)
				}
				p.report.Inputs = append(p.report.Inputs, Input{s.FilterKey, input})
				if input.Changed() {
					p.action(base, navigationview.Preference, "query", edit.Value, "", "", "button", false)
				}
				if s.Filter != "" && stdwidgets.GuardedClick(p.button(c, "clear", "close", frame.Text("清除侧栏过滤")).Size(22, 24), s.Token, true) {
					p.action(base, navigationview.Preference, "query", "", "", "", "button", false)
				}
			})

			icon, label, tip := "collapse", "折叠侧栏分组", "折叠全部分组和目录"
			if s.AllClosed {
				icon, label, tip = "expand", "展开侧栏分组", "展开全部分组和目录"
			}
			if stdwidgets.GuardedClick(p.button(c, "expand", icon, frame.Text(label)).Tooltip(frame.Text(tip)), s.Token, true) {
				p.action(base, navigationview.Expand, "", "", "", "", "button", s.AllClosed)
			}
		})
		ui.Row(c).FillWidth().MinWidth(0).Gap(4).AlignItems(ui.Center).Children(func() {
			p.scopeMenu(c, "scope", s.ScopeLabel, commands, base).Label(frame.Text("历史范围")).Tooltip(s.ScopeTip).Grow(1).MinWidth(0).Shrink(1)
			ui.ButtonBase(c.Key("options")).Menu(func(menu *ui.Menu) {
				p.sidebarMenu(menu, commands, navigationcommand.Target{Area: "options"}, base)
			}).Label(frame.Text("侧栏选项")).Tooltip(frame.Text("侧栏排序与显示；不改变历史范围")).Size(26, 24).Shrink(0).Children(func() { p.icon(c, "settings").Size(14, 14) })
		})
		indicator := ui.Box(c).FillWidth().Height(2).Margin(3, 0).Shrink(0)
		if count == 0 {
			viewui.Typeface(ui.Text(c, s.Empty).FontSize(11), s.Font, s.FontSize).TextColor(c.Theme().TextMuted).Padding(6, 4)
		}
		p.list.Selected = nil
		p.list.Key = func(i int) any { return s.Scene + ":" + frame.SidebarRow(i).Key }
		list := ui.List(c, &p.list, count, func(i int) {
			p.anchor.Row(c, i)
			item := frame.SidebarRow(i)
			target := navigationcommand.Target{Area: "row", Index: i, Row: item.Key}
			rowHeight := max(float32(22), s.FontSize+8)
			height := rowHeight
			if item.Header && i > 0 {
				height += 8
			}
			ui.Column(c.Key(item.Key)).FillWidth().Height(height).Justify(ui.End).Children(func() {
				var outline ui.Color
				if s.Cursor == i && !s.CursorIsFallback {
					outline = c.Theme().Focus
					if !p.list.FocusWithin(c) {
						outline = c.Theme().Background.Mix(outline, .52)
					}
				}
				// The one-point border is part of the fixed 12-point scrollbar gutter.
				row := ui.Row(c.Key(item.NativeKey+":context")).FillWidth().MinWidth(0).Height(rowHeight).
					Border(1, outline).Radius(3).Padding(0, 11, 0, 1).Gap(3).AlignItems(ui.Center)
				if !s.NoRowHover && row.Hovered() {
					row.Background(c.Theme().SurfaceHover)
				}
				row.ContextMenu(func(menu *ui.Menu) { p.sidebarMenu(menu, commands, target, base) })
				row.Children(func() {
					ui.Box(c).Width(float32(min(item.Depth, 4)) * viewui.TreeStep).Shrink(0)
					button := ui.ButtonBase(c.Key(item.NativeKey)).Justify(ui.Start).Role(ui.RoleButton).Label(item.Label).Grow(1).MinWidth(0).Shrink(1).Tooltip(item.Tooltip)
					button = p.focus.Bind(c, button, "row:"+item.Key, true)
					button.Children(func() {
						ui.Row(c).FillWidth().MinWidth(0).Gap(4).AlignItems(ui.Center).Children(func() {
							ui.Row(c).Shrink(0).Children(func() {
								viewui.TreeSlot(c).Children(func() {
									if item.Header || item.Folder {
										icon := "disclosure-open"
										if item.Closed {
											icon = "disclosure-closed"
										}
										p.icon(c, icon).Size(12, 12).TextColor(c.Theme().TextMuted)
									}
								})
								viewui.TreeSlot(c).Children(func() { p.icon(c, item.Icon) })
							})
							if item.Reference {
								name := ui.Row(c).MinWidth(0).Shrink(1).Grow(1).Gap(0).Clip()
								name.Children(func() {
									if item.LabelFocus > 0 {
										shown := viewui.ReferenceFit(c, item.Label, item.LabelFocus, s.Filter, name.Bounds().W, s.Font, s.FontSize)
										viewui.Typeface(ui.Text(c, shown).FontSize(11), s.Font, s.FontSize).SingleLine().MinWidth(0).Shrink(1)
										return
									}
									viewui.Typeface(ui.Text(c, item.LabelHead).FontSize(11), s.Font, s.FontSize).FontWeight(400).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
									if item.LabelTail != "" {
										viewui.Typeface(ui.Text(c, item.LabelTail).FontSize(11), s.Font, s.FontSize).FontWeight(400).SingleLine().Shrink(0)
									}
								})
							} else {
								text := viewui.Typeface(ui.Text(c, item.Label).FontSize(11), s.Font, s.FontSize).FontWeight(400).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Grow(1)
								if item.Header {
									text.FontWeight(500).TextColor(c.Theme().TextMuted)
								}
								if item.CustomOrder {
									p.icon(c, "sort").Size(12, 12).Shrink(0).TextColor(c.Theme().TextMuted).Role(ui.RoleImage).Label(frame.Text("独立分组排序")).Tooltip(frame.Text("此分组使用独立排序，右键修改"))
								}
							}
						})
					})
					if stdwidgets.GuardedClick(button, base.Token, true) {
						p.action(base, navigationview.Navigate, "", "", item.Key, "activate", "button", false)
					}
					if !item.Header && !item.Folder {
						show := row.Hovered() || button.FocusVisible() || (row.FocusWithin() && p.actionFocus == item.Key)
						if item.ContextMarker != "" {
							viewui.Typeface(ui.Text(c, item.ContextMarker).FontSize(10), s.Font, s.FontSize).FontWeight(400).Shrink(0).TextColor(c.Theme().TextMuted).Description(frame.Text("当前工作区或其实际 HEAD 分支；与历史范围勾选无关"))
						}
						var actions []navigationview.QuickAction
						if show {
							actions = commands.QuickActions(target)
						}
						ui.Row(c).Shrink(0).Gap(2).AlignItems(ui.Center).Children(func() {
							p.sidebarActions(c, item, target, base, actions)
						})
					}
				})
			})
		}).Grow(1).FillWidth().Focusable().Label(frame.Text("侧栏列表"))
		p.anchor.Track(c, &p.list, list)
		for _, key := range []struct {
			key       ui.Key
			direction string
		}{{ui.KeyUp, "previous"}, {ui.KeyDown, "next"}, {ui.KeyLeft, "close"}, {ui.KeyRight, "open"}} {
			list.OnShortcut(0, key.key, func() { p.action(base, navigationview.Navigate, "", "", "", key.direction, "shortcut", false) })
		}
		if p.list.Focused(c) {
			list.OnShortcut(0, ui.KeyEnter, func() { p.action(base, navigationview.Navigate, "", "", "", "activate", "shortcut", false) })
		}
		p.focused, p.focusWithin = p.list.Focused(c), p.list.FocusWithin(c)
		if p.focused && (s.Cursor < 0 || s.CursorIsFallback) {
			indicator.Background(c.Theme().Focus)
		}
	})
	p.report.Scene = s.Scene
	p.report.Reading = navigationview.Reading{Position: p.anchor.Position(), Version: p.version}
	p.report.Focused, p.report.FocusWithin = p.focused, p.focusWithin
	return p.drain()
}
