package searchui

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"xggit/internal/searchview"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewui"
)

func (p *native) control(c *ui.Context, slot string, control searchview.Control) ui.Element {
	if control.Key == "" {
		return ui.Element{}
	}
	v := p.frame.Values()
	enabled := !control.Disabled && !v.Disabled
	b := ui.ButtonBase(c.Key(slot)).Role(ui.RoleButton).Label(control.Label).Tooltip(control.Tooltip).Disabled(!enabled).Selected(control.Selected)
	if control.Icon != "" {
		b.Size(24, 24).Children(func() { ui.Icon(c, p.frame.Icon(control.Icon)).Size(14, 14) })
	} else {
		b.Height(24).Padding(2, 7).Children(func() {
			caption := control.Caption
			if caption == "" {
				caption = control.Label
			}
			ui.Text(c, caption).SingleLine()
		})
	}
	if stdwidgets.GuardedClick(b, v.Token+":"+control.Key+":"+control.Scope, enabled) {
		p.action("control", control.Key, "", "", "button", false)
	}
	return b
}
func (p *native) textField(c *ui.Context, name string, field searchview.Field) viewui.TextEdit {
	style := p.frame.Style()
	edit := viewui.TextInput(c, field.Key, field.Lifetime, field.Value, viewui.TextDecoration{Decorated: style.InputDecorated, Border: style.InputBorder})
	input := edit.Element.Label(field.Label).Placeholder(field.Placeholder).MinWidth(0).Disabled(p.frame.Values().Disabled)
	p.report.Inputs = append(p.report.Inputs, Input{field.Key, input})
	if p.composing == nil {
		p.composing = map[string]bool{}
	}
	input.OnSubmit(func() {
		if name == "query" && !p.composing[name] {
			p.submitKey = edit.Value
			p.submitPending = true
		}
	})
	p.composing[name] = input.Composing()
	input.HandleInput(func(ev ui.InputEvent) bool {
		return p.composing[name] && ev.Kind == ui.InputKeyDown && ev.Mods == 0 && (ev.Key == ui.KeyEnter || ev.Key == ui.KeyEscape || ev.Key == ui.KeyDown || ev.Key == ui.KeyUp)
	})
	if input.Changed() {
		p.action("edit", "", name, edit.Value, "button", false)
	}
	edit.Element = input
	return edit
}
func (p *native) records(c *ui.Context) {
	v := p.frame.Values()
	button := p.control(c, "records", v.Records)
	open := v.RecordsOpen
	ui.Popover(c, button, &open, func() {
		ui.Column(c).Width(min(float32(440), max(float32(240), c.Root().Bounds().W-32))).Padding(7).Gap(5).Children(func() {
			var input ui.Element
			ui.Row(c).FillWidth().MinWidth(0).Gap(4).Children(func() {
				edit := p.textField(c, "search-records", v.RecordFilter)
				input = edit.Element.Grow(1).Shrink(1)
				if v.RecordFilter.Value != "" {
					b := ui.Button(c.Key("clear-record-filter"), p.frame.Text("clear-record-filter")).Height(24)
					if stdwidgets.GuardedClick(b, v.Token, !v.Disabled) {
						p.action("edit", "", "search-records", "", "button", false)
					}
				}
			})
			records := p.frame.Records()
			ids := make([]string, len(records))
			for i, r := range records {
				ids[i] = r.Key
			}
			list, selected, reveal, submit := viewui.RecordList(c, button, input, v.RecordFilter.Value, ids, p.composing["search-records"])
			empty := p.frame.Text("no-records")
			if v.RecordFilter.Value != "" {
				empty = p.frame.Text("没有匹配的记录")
			}
			if submit && selected >= 0 {
				record := records[selected]
				if !(record.Replay.Disabled || v.Disabled) {
					p.action("control", record.Replay.Key, "", "", "shortcut", false)
				}
			}
			list.Children(func() {
				if len(records) == 0 {
					ui.Text(c, empty).Padding(8).TextColor(c.Theme().TextMuted)
				}
				for i, record := range records {
					ui.Row(c.Key(record.Key)).FillWidth().MinWidth(0).Gap(4).AlignItems(ui.Center).Children(func() {
						b := ui.ButtonBase(c.Key(record.Replay.Key)).Role(ui.RoleButton).Label(record.Replay.Label).Disabled(record.Replay.Disabled || v.Disabled).Grow(1).MinWidth(0).Shrink(1).Padding(5, 6).Radius(3).Tooltip(record.Tooltip)
						if i == selected {
							b.Background(c.Theme().Selection)
							if reveal {
								b.ScrollIntoView()
							}
						} else if b.FocusVisible() || !v.NoRecordHover && b.Hovered() {
							b.Background(c.Theme().SurfaceHover)
						}
						b.Children(func() {
							ui.Column(c).FillWidth().MinWidth(0).Children(func() {
								ui.Text(c, record.Title).SingleLine().Ellipsis("…").FillWidth()
								ui.Text(c, record.Detail).FontSize(10).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").FillWidth()
							})
						})
						if b.Clicked() {
							p.action("control", record.Replay.Key, "", "", "button", false)
						}
						p.control(c, record.Key+":star", record.Star)
						p.control(c, record.Key+":delete", record.Delete)
					})
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, p.frame.Text("↑↓ 选择 · ↵ 执行搜索")).FontSize(10).SingleLine().Ellipsis("…").Grow(1).MinWidth(0).TextColor(c.Theme().TextMuted)
				clear := v.ClearRecords
				if v.RecordFilter.Value == "" && !clear.Disabled && clear.Key != "" && !v.Disabled {
					type confirmation struct{ token string }
					confirm := ui.Local(input, "confirm-records", func() confirmation { return confirmation{} })
					ui.MenuButton(c.Key("records-clear"), clear.Label, func(m *ui.Menu) {
						if !m.Item(p.frame.Text("确认清除本仓库全部未收藏记录")).Chosen() {
							confirm.token = v.Token
							return
						}
						if confirm.token == v.Token {
							p.action("control", clear.Key, "", "", "menu", false)
						}
					}).Height(24).Shrink(0)
				}
			})
		})
	}).Label(p.frame.Text("records"))
	if open != v.RecordsOpen {
		p.action("records", "", "", "", "button", open)
	}
}
func (p *native) toolbar(c *ui.Context, width float32) {
	frame := p.frame
	v := frame.Values()
	document := frame.Document().Values()
	ui.Row(c).Padding(6).Gap(4).AlignItems(ui.Center).Children(func() {
		rev := document.Revision[:min(len(document.Revision), max(1, frame.Style().HashLength))]
		actionLabel := frame.Text("actions")
		if width > 0 && width < 680 {
			ui.Text(c, rev).Font("monospace").FontSize(11).MaxWidth(80).SingleLine().Tooltip(frame.Text("revision") + document.Revision)
			if frame.Icon("toc") != nil {
				actionLabel = ""
			}
		} else {
			ui.Text(c, frame.Text("revision")+rev).Tooltip(document.Revision)
		}
		if document.Subset {
			ui.Text(c, v.Query.Value).SingleLine().Ellipsis("…").MinWidth(0).Grow(1)
		} else {
			edit := p.textField(c, "query", v.Query)
			edit.Element.Grow(1).Shrink(1)
			if v.Query.Value != "" {
				p.control(c, "clear-query", v.ClearQuery)
			}
			p.control(c, "regexp", v.RegexpControl)
			enabled := !v.Search.Disabled && !v.Disabled
			b := ui.Button(c.Key("submit"), v.Search.Label).Tooltip(v.Search.Tooltip).Disabled(!enabled)
			if stdwidgets.GuardedClick(b, v.Token, enabled) {
				p.action("submit", "", "query", edit.Value, "button", false)
			}
		}
		p.records(c)
		if width >= 820 && v.Selection != "" {
			ui.Text(c, v.Selection).FontSize(11).Bold().Shrink(0).Tooltip(fmt.Sprintf(frame.Text("counts"), v.Files, frame.Document().Len()))
		} else if width >= 820 {
			ui.Text(c, fmt.Sprintf(frame.Text("counts"), v.Files, frame.Document().Len())).FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0).Margin(0, 4)
		}
		p.control(c, "previous", v.Previous)
		p.control(c, "next", v.Next)
		p.control(c, "open-results", v.OpenResults)
		b := ui.MenuButton(c.Key("result-actions"), actionLabel, func(m *ui.Menu) { p.menu(m) }).Label(frame.Text("actions")).Tooltip(frame.Text("actions")).Height(24)
		if icon := frame.Icon("toc"); icon != nil {
			b.Children(func() { ui.Icon(c, icon).Size(14, 14) })
		}
	})
}
