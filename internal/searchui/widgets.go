package searchui

import (
	"github.com/egoist/mygo/ui"
	"xggit/internal/searchview"
	"xggit/internal/viewui"
)

type controlIdentity struct{ Key, Scope string }

func (p *native) control(c *ui.Context, control searchview.Control) ui.Element {
	if control.Key == "" {
		return ui.Element{}
	}
	b := ui.ButtonBase(c.Key(controlIdentity{Key: control.Key, Scope: control.Scope})).Role(ui.RoleButton).Label(control.Label).Tooltip(control.Tooltip).Disabled(control.Disabled || p.frame.Values().Disabled).Selected(control.Selected)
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
	if b.Clicked() {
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
	button := p.control(c, v.Records)
	open := v.RecordsOpen
	ui.Popover(c, button, &open, func() {
		ui.Column(c).Width(min(float32(440), max(float32(240), c.Root().Bounds().W-32))).Padding(7).Gap(5).Children(func() {
			ui.Row(c).FillWidth().MinWidth(0).Gap(4).Children(func() {
				edit := p.textField(c, "search-records", v.RecordFilter)
				edit.Element.Grow(1).Shrink(1)
				if v.RecordFilter.Value != "" {
					b := ui.Button(c.Key(v.RecordFilter.Value), p.frame.Text("clear-record-filter")).Height(24)
					if b.Clicked() {
						p.action("edit", "", "search-records", "", "button", false)
					}
				}
			})
			records := p.frame.Records()
			ui.Scroll(c).MaxHeight(340).FillWidth().Children(func() {
				if len(records) == 0 {
					ui.Text(c, p.frame.Text("no-records")).Padding(8).TextColor(c.Theme().TextMuted)
				}
				for _, record := range records {
					ui.Row(c.Key(record.Key)).FillWidth().MinWidth(0).Gap(4).AlignItems(ui.Center).Children(func() {
						b := ui.ButtonBase(c.Key(record.Replay.Key)).Role(ui.RoleButton).Label(record.Replay.Label).Disabled(record.Replay.Disabled || v.Disabled).Grow(1).MinWidth(0).Shrink(1).Padding(5, 6).Radius(3).Tooltip(record.Tooltip)
						if b.FocusVisible() || !v.NoRecordHover && b.Hovered() {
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
						p.control(c, record.Star)
						p.control(c, record.Delete)
					})
				}
			})
			p.control(c, v.ClearRecords)
		})
	}).Label(p.frame.Text("records"))
	if open != v.RecordsOpen {
		p.action("records", "", "", "", "button", open)
	}
}
func (p *native) toolbar(c *ui.Context) {
	frame := p.frame
	v := frame.Values()
	document := frame.Document().Values()
	ui.Row(c).Padding(6).Gap(6).Children(func() {
		ui.Text(c, frame.Text("revision")+document.Revision[:min(len(document.Revision), max(1, frame.Style().HashLength))])
		if document.Subset {
			ui.Text(c, v.Query.Value).SingleLine().Ellipsis("…").MinWidth(0).Grow(1)
		} else {
			edit := p.textField(c, "query", v.Query)
			edit.Element.Grow(1).Shrink(1)
			if v.Query.Value != "" {
				p.control(c, v.ClearQuery)
			}
			p.control(c, v.RegexpControl)
			b := ui.Button(c.Key(v.Search.Key), v.Search.Label).Tooltip(v.Search.Tooltip).Disabled(v.Search.Disabled || v.Disabled)
			if b.Clicked() {
				p.action("submit", "", "query", edit.Value, "button", false)
			}
		}
		p.records(c)
		p.control(c, v.Previous)
		p.control(c, v.Next)
		p.control(c, v.OpenResults)
		b := ui.MenuButton(c.Key(v.Token), frame.Text("actions"), func(m *ui.Menu) { p.menu(m) }).Label(frame.Text("actions")).Height(24)
		if icon := frame.Icon("toc"); icon != nil {
			b.Children(func() { ui.Icon(c, icon).Size(14, 14) })
		}
	})
}
