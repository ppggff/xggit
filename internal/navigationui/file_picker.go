package navigationui

import (
	"github.com/egoist/mygo/ui"
	"unicode/utf8"
	"xggit/internal/navigationview"
	"xggit/internal/viewui"
)

func (r *Runtime) FilePicker(c *ui.Context, frame navigationview.Snapshot) Report {
	p := &r.filePicker
	p.frame = frame
	v := frame.Values()
	f := v.FilePicker
	p.mount(f.Scene, f.Reading, f.RevealSerial, f.RevealIndex)
	revisionFocus := false
	wasComposing := p.revisionComposing || p.queryComposing
	p.focus.Begin(c, f.Scene)
	defer p.focus.End()
	base := Action{Scene: f.Scene, Token: f.Token}
	open := f.Open
	c = c.Key(f.Scene)
	bounds := c.Root().Bounds()
	w, h := bounds.W, bounds.H
	if w <= 0 {
		w = 1000
	}
	if h <= 0 {
		h = 700
	}
	ui.DialogBase(c, &open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, .35)).Padding(64, 16, 16).Justify(ui.Start).AlignItems(ui.Center)
		panel.Width(min(float32(760), max(float32(260), w-40))).Height(min(float32(560), max(float32(160), h-80), float32(176+min(14, max(1, len(f.Rows)))*26))).Background(c.Theme().Background).Border(1, c.Theme().Border).Radius(7).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .3)).Label(frame.Text("版本文件"))
		ui.Column(c).Fill().Padding(8, 12).Gap(7).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, frame.Text("版本文件")).FontSize(15).Bold().Grow(1)
				if p.button(c, f.TargetKey+":commands", "code", frame.Text("命令与状态")).Clicked() {
					p.action(base, navigationview.Commands, "", "", "", "", "button", false)
				}
				if p.button(c, f.Token+":close", "close", frame.Text("关闭版本文件选择")).Clicked() {
					p.action(base, navigationview.Close, "", "", "", "", "button", false)
				}
			})

			ui.Row(c).FillWidth().MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
				edit := viewui.TextInput(c, "version-files/revision", f.RevisionLifetime, f.RevisionDraft, viewui.TextDecoration{Decorated: v.Style.InputDecorated, Border: v.Style.InputBorder})
				input := edit.Element.MinWidth(0).Grow(1).Placeholder(frame.Text("提交 / 分支 / tag")).Label(frame.Text("版本草稿")).OnSubmit(func() {
					if !p.revisionComposing {
						p.submitRole = "revision"
					}
				})
				p.report.Inputs = append(p.report.Inputs, Input{"version-files/revision", input})
				if !input.Composing() {
					if input.Shortcut(0, ui.KeyDown) {
						p.action(base, navigationview.Select, "", "", "", "next", "shortcut", false)
					}
					if input.Shortcut(0, ui.KeyUp) {
						p.action(base, navigationview.Select, "", "", "", "previous", "shortcut", false)
					}
				}
				if input.Changed() {
					p.action(base, navigationview.Input, "revision", edit.Value, "", "", "button", false)
				}
				p.revisionComposing = input.Composing()
				input.HandleInput(func(ev ui.InputEvent) bool {
					return p.revisionComposing && ev.Kind == ui.InputKeyDown && ev.Mods == 0 && (ev.Key == ui.KeyEnter || ev.Key == ui.KeyUp || ev.Key == ui.KeyDown || ev.Key == ui.KeyEscape)
				})
				if f.FocusRevision && !f.CommandsOpen && f.FocusSerial != 0 && f.FocusSerial != p.focusSerial {
					input.Focus()
					p.focusSerial = f.FocusSerial
					p.report.FocusConsumed = f.FocusSerial
				}
				revisionFocus = input.FocusWithin()
				loadText := frame.Text("加载文件")
				if f.Loaded {
					loadText = frame.Text("刷新")
				}
				var load ui.Element
				if f.Loaded {
					load = ui.Button(c.Key(f.Token+":load"), loadText)
				} else {
					load = ui.PrimaryButton(c.Key(f.Token+":load"), loadText)
				}
				if load.Label(frame.Text("加载版本文件候选")).Tooltip(frame.Text("加载版本文件候选")).Shrink(0).Clicked() {
					p.action(base, navigationview.Load, "", "", "", "", "button", false)
				}
				if f.Loading && p.button(c, f.Token+":cancel", "close", frame.Text("取消版本文件查询")).Clicked() {
					p.action(base, navigationview.Cancel, "", "", "", "", "button", false)
				}
			})
			ui.Row(c).FillWidth().MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
				edit := viewui.TextInput(c, "version-files/query", f.QueryLifetime, f.Query, viewui.TextDecoration{Decorated: v.Style.InputDecorated, Border: v.Style.InputBorder})
				input := edit.Element.MinWidth(0).Grow(1).Placeholder(frame.Text("筛选文件路径…")).Label(frame.Text("路径 fuzzy 查询")).OnSubmit(func() {
					if !p.queryComposing {
						p.submitRole = "query"
					}
				})
				p.report.Inputs = append(p.report.Inputs, Input{"version-files/query", input})
				if !input.Composing() {
					if input.Shortcut(0, ui.KeyDown) {
						p.action(base, navigationview.Select, "", "", "", "next", "shortcut", false)
					}
					if input.Shortcut(0, ui.KeyUp) {
						p.action(base, navigationview.Select, "", "", "", "previous", "shortcut", false)
					}
				}
				p.queryComposing = input.Composing()
				input.HandleInput(func(ev ui.InputEvent) bool {
					return p.queryComposing && ev.Kind == ui.InputKeyDown && ev.Mods == 0 && (ev.Key == ui.KeyEnter || ev.Key == ui.KeyUp || ev.Key == ui.KeyDown || ev.Key == ui.KeyEscape)
				})
				if f.FocusQuery && !f.CommandsOpen && f.FocusSerial != 0 && f.FocusSerial != p.focusSerial {
					input.Focus()
					p.focusSerial = f.FocusSerial
					p.report.FocusConsumed = f.FocusSerial
				}
				if input.Changed() {
					p.action(base, navigationview.Input, "query", edit.Value, "", "", "button", false)
				}
				if f.Query != "" && p.button(c, f.Token+":clear", "close", frame.Text("清除路径查询")).Clicked() {
					p.action(base, navigationview.Input, "query", "", "", "", "button", false)
				}
				choice := base
				choice.Kind = navigationview.Category
				p.choice(c, f.Token+":kind", frame.Text("文件跳转方式"), f.Kind, []navigationview.Choice{{ID: "history", Label: frame.Text("文件历史")}, {ID: "blame", Label: "Blame"}}, choice).Width(115)
			})
			p.composing = wasComposing || p.revisionComposing || p.queryComposing
			ui.Text(c, f.Status).FillWidth().SingleLine().Ellipsis("…").FontSize(11).TextColor(c.Theme().TextMuted).Tooltip(f.ResolvedRevision)
			if f.Error != "" {
				ui.Text(c, f.Error).FillWidth().SingleLine().Ellipsis("…").Tooltip(f.Error + "\n" + f.ResolvedRevision).FontSize(11).TextColor(c.Theme().Danger)
			}
			if f.Loaded && len(f.Rows) == 0 {
				message := "没有匹配的文件路径"
				if f.PathCount == 0 {
					message = "此版本没有文件"
				}
				ui.Text(c, frame.Text(message)).FontSize(12).TextColor(c.Theme().TextMuted)
			}
			p.list.Key = func(i int) any { return f.Scene + ":" + f.Rows[i].Path }
			list := ui.List(c, &p.list, len(f.Rows), func(i int) {
				p.anchor.Row(c, i)
				item := f.Rows[i]
				selected := i == f.Selected
				row := ui.ButtonBase(c.Key(item.Key)).Role(ui.RoleButton).Label(item.Path).FillWidth().MinWidth(0).Padding(5, 7)
				row = p.focus.Bind(c, row, "path:"+item.Path, true)
				row.OnClick(func() { p.action(base, navigationview.Select, "", "", item.Path, "", "button", false) })
				row.HandleInput(func(ev ui.InputEvent) bool {
					if ev.Kind == ui.InputPointerDown && ev.Clicks == 2 {
						p.action(base, navigationview.Activate, "", "", item.Path, "", "button", false)
						return true
					}
					return false
				})
				fg := c.Theme().Text
				if selected {
					row.Background(c.Theme().Accent)
					fg = c.Theme().AccentText
				} else if !f.NoRowHover && row.Hovered() {
					row.Background(c.Theme().SurfaceHover)
				}
				row.Children(func() {
					ui.Row(c).FillWidth().MinWidth(0).Gap(6).Children(func() {
						p.icon(c, "file").TextColor(fg)
						slot := ui.Row(c).MinWidth(0).Shrink(1).Grow(1).Clip().Tooltip(item.Path)
						slot.Children(func() {
							hits := append([]int(nil), item.HeadMatches...)
							for _, pos := range item.TailMatches {
								hits = append(hits, utf8.RuneCountInString(item.Head)+pos)
							}
							name, marked := viewui.PickerLabel(c, item.Path, item.Hint, hits, slot.Bounds().W)
							ui.RichText(c, navigationSpans(name, marked, fg, fg)...).FontSize(12).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
						})
					})
				})
			}).Grow(1).MinHeight(0).FillWidth().Label(frame.Text("版本文件候选"))
			p.anchor.Track(c, &p.list, list)
			list.OnShortcut(0, ui.KeyDown, func() {
				if !p.composing {
					p.action(base, navigationview.Select, "", "", "", "next", "shortcut", false)
				}
			})
			list.OnShortcut(0, ui.KeyUp, func() {
				if !p.composing {
					p.action(base, navigationview.Select, "", "", "", "previous", "shortcut", false)
				}
			})
			list.OnShortcut(0, ui.KeyEnter, func() {
				if !p.composing {
					p.submit = true
				}
			})
			c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyK, func() { p.action(base, navigationview.Commands, "", "", "", "", "shortcut", false) })
			ui.Row(c).FillWidth().MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
				hint := frame.Text("↑↓ 选择 · ↵ 打开文件历史 · Esc 关闭")
				if f.Kind == "blame" {
					hint = frame.Text("↑↓ 选择 · ↵ 打开 Blame · Esc 关闭")
				}
				if revisionFocus {
					hint = frame.Text("↵ 加载文件 · Esc 关闭")
				} else if !f.Loaded || f.Selected < 0 {
					hint = frame.Text("Esc 关闭")
				}
				ui.Text(c, hint).SingleLine().Ellipsis("…").FontSize(10).TextColor(c.Theme().TextMuted).MinWidth(0).Grow(1)
				if f.Matched > len(f.Rows) {
					ui.Text(c, frame.Text("仅显示前 50 项")).FontSize(10).TextColor(c.Theme().TextMuted)
				}
				if ui.PrimaryButton(c.Key(f.Token+":open"), frame.Text("打开")).MinWidth(56).Shrink(0).Disabled(!f.Loaded || f.Selected < 0).Clicked() {
					p.action(base, navigationview.Activate, "", "", "", "", "button", false)
				}
			})
			if !p.composing {
				if p.submitRole == "revision" {
					p.action(base, navigationview.Load, "", "", "", "", "button", false)
				} else if p.submitRole == "query" || p.submit {
					p.action(base, navigationview.Activate, "", "", "", "", "shortcut", false)
				}
			}
			p.submit = false
			p.submitRole = ""
		})
	})
	if f.Open && !open && !p.composing {
		p.action(base, navigationview.Close, "", "", "", "", "internal", false)
	}
	p.report.Scene = f.Scene
	p.report.Reading = navigationview.Reading{Position: p.anchor.Position(), Version: p.version}
	return p.drain()
}
