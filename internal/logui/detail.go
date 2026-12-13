package logui

import "xggit/internal/stdreader"

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"unicode/utf8"
	"xggit/internal/logview"
	"xggit/internal/viewui"
)

type readerFrame struct {
	console logview.Values
	detail  logview.Detail
}

func (r *Runtime) readerEvent(frame readerFrame, intent ReaderIntent, source string) {
	v, d := frame.console, frame.detail
	r.report.Actions = append(r.report.Actions, Action{Kind: logview.Reader, ReaderVersion: d.ReaderVersion, Scene: v.Scene, Token: v.Token, DetailScene: d.Scene, ReaderToken: d.ReaderToken, Source: source, Reader: intent})
}
func (r *Runtime) readerShortcut(frame readerFrame, reading stdreader.ReadingState, event ui.InputEvent) bool {
	if event.Kind != ui.InputKeyDown {
		return false
	}
	intent := ReaderIntent{}
	switch {
	case event.Mods == 0 && event.Key == ui.KeyEscape:
		if reading.GoToOpen {
			intent.Mode = "goto.close"
		} else if reading.FindOpen {
			intent.Mode = "find.close"
		}
	case (event.Mods == ui.Cmd || event.Mods == ui.Cmd|ui.Alt) && event.Key == ui.KeyF || event.Mods == ui.Cmd|ui.Shift && event.Key == ui.KeyH:
		intent.Mode = "find.open"
	case event.Mods == ui.Cmd && event.Key == ui.KeyE:
		intent.Mode = "find.seed"
	case event.Mods == ui.Cmd|ui.Alt && event.Key == ui.KeyL:
		intent.Mode = "find.selection"
	case event.Mods == ui.Cmd && event.Key == ui.KeyG:
		intent.Mode = "find.move"
		intent.Direction = "next"
	case event.Mods == ui.Cmd|ui.Shift && event.Key == ui.KeyG:
		intent.Mode = "find.move"
		intent.Direction = "previous"
	case event.Mods == ui.Ctrl && event.Key == ui.KeyG:
		intent.Mode = "goto"
	}
	if intent.Mode == "" {
		return false
	}
	r.readerEvent(frame, intent, "shortcut")
	return true
}
func (r *Runtime) readerButton(c *ui.Context, name, label string) ui.Element {
	d := r.frame.Detail()
	b := ui.ButtonBase(c.Key(fmt.Sprintf("%s:%d:%s", d.ReaderToken, d.ReaderVersion, name))).Size(20, 20).Shrink(0).Radius(3).KeepFocus().Role(ui.RoleButton).Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	return b.Children(func() { r.icon(c, name).Size(12, 12).TextColor(c.Theme().Text) })
}
func (r *Runtime) readerField(c *ui.Context, frame readerFrame, kind, value string, input ui.Element) {
	composing := ui.Local(input, "reader-field-composing", func() bool { return false })
	if frame.detail.FocusSerial != 0 && frame.detail.FocusKind == kind {
		input.Focus().SetTextSelection(0, utf8.RuneCountInString(value))
		r.report.FocusConsumed = frame.detail.FocusSerial
	}
	if input.Changed() {
		intent := ReaderIntent{Mode: kind}
		if kind == "find" {
			intent.Mode = "find.edit"
			intent.Query = value
			intent.HasQuery = true
		} else {
			intent.Line = value
			intent.HasLine = true
		}
		r.readerEvent(frame, intent, "button")
	}
	wasComposing := *composing
	*composing = input.Composing()
	for _, key := range []struct {
		Mods ui.Modifiers
		Key  ui.Key
	}{{ui.Cmd, ui.KeyF}, {ui.Cmd | ui.Alt, ui.KeyF}, {ui.Cmd | ui.Shift, ui.KeyH}, {ui.Cmd, ui.KeyE}, {ui.Cmd | ui.Alt, ui.KeyL}, {ui.Cmd, ui.KeyG}, {ui.Cmd | ui.Shift, ui.KeyG}, {ui.Ctrl, ui.KeyG}} {
		mods, keyCode := key.Mods, key.Key
		input.OnShortcut(mods, keyCode, func() {
			if !*composing {
				body := r.editors[frame.detail.ReaderToken]
				if body != nil {
					r.readerShortcut(frame, body.SnapshotReading(), ui.InputEvent{Kind: ui.InputKeyDown, Mods: mods, Key: keyCode})
				}
			}
		})
	}
	input.HandleInput(func(event ui.InputEvent) bool {
		return *composing && event.Kind == ui.InputKeyDown && (event.Key == ui.KeyEnter || event.Key == ui.KeyEscape)
	})
	if input.Submitted() && !wasComposing && !input.Composing() {
		intent := ReaderIntent{Mode: "goto.apply"}
		if kind == "find" {
			intent.Mode = "find.move"
			intent.Direction = "next"
			if c.Modifiers()&ui.Shift != 0 {
				intent.Direction = "previous"
			}
			if c.Modifiers()&ui.Alt != 0 && c.Modifiers()&ui.Shift == 0 {
				intent.Mode = "find.all"
			}
		}
		r.readerEvent(frame, intent, "shortcut")
	}
	if input.Shortcut(0, ui.KeyEscape) && !*composing {
		r.readerEvent(frame, ReaderIntent{Mode: kind + ".close"}, "shortcut")
	}
}
func (r *Runtime) findPanel(c *ui.Context, bar ui.Element, f *stdreader.FindBar, frame readerFrame) {
	t := c.Theme()
	bar.Column().Gap(3).Padding(4).Background(t.Surface).Border(1, t.Border).Radius(t.Radius)
	bar.Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(3).AlignItems(ui.Center).Children(func() {
			key := frame.detail.FindKey
			edit := viewui.TextInput(c, key, frame.detail.ReaderToken, *f.Query(), viewui.TextDecoration{Decorated: frame.console.Style.InputDecorated, Border: frame.console.Style.InputBorder})
			input := edit.Element.Grow(1).MinWidth(0).Padding(3, 4).Background(t.Background).Border(1, t.Border).Radius(3).FontSize(t.FontSize - 1).Placeholder(r.frame.Text("查找文本")).Label(r.frame.Text("查找文本"))
			r.report.Inputs = append(r.report.Inputs, Input{key, input})
			input.AutoFocus()
			r.readerField(c, frame, "find", edit.Value, input)
			if r.readerButton(c, "close", r.frame.Text("关闭文件内查找")).Clicked() {
				r.readerEvent(frame, ReaderIntent{Mode: "find.close"}, "button")
			}
		})
		ui.Row(c).FillWidth().MinWidth(0).Gap(3).Wrap().AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(2).Shrink(0).Children(func() {
				for _, option := range []struct {
					On                bool
					Name, Text, Label string
				}{{*f.CaseSensitive(), "caseSensitive", "Aa", "区分大小写"}, {*f.WholeWord(), "wholeWord", "ab", "全词匹配"}, {*f.Regexp(), "regexp", ".*", "正则表达式"}, {*f.InSelection(), "inSelection", "[ ]", "仅选中范围"}} {
					on := option.On
					b := ui.ToggleBase(c, &on).Size(20, 20).Shrink(0).Radius(3).KeepFocus().Label(r.frame.Text(option.Label)).Tooltip(r.frame.Text(option.Label))
					if on {
						b.Background(t.Selection).TextColor(t.Text).Border(1, t.Focus)
					} else if b.Hovered() {
						b.Background(t.SurfaceHover)
					}
					b.Children(func() { ui.Text(c, option.Text).FontSize(10) })
					if b.Changed() {
						r.readerEvent(frame, ReaderIntent{Mode: "find.edit", Option: option.Name, Enabled: on}, "button")
					}
				}
			})
			ui.Row(c).Gap(2).Shrink(1).MinWidth(0).AlignItems(ui.Center).Children(func() {
				label, tip, bad := f.Feedback(r.frame.Text("正则无效"), r.frame.Text("正则无效 · 缺少 ]"), r.frame.Text("没有匹配"))
				color := t.TextMuted
				if bad {
					color = t.Danger
				}
				ui.Text(c, label).Role(ui.RoleStatus).Tooltip(tip).FontSize(11).TextColor(color).SingleLine().MinWidth(0).MaxWidth(160).Ellipsis("…")
				if r.readerButton(c, "up", r.frame.Text("上一个匹配")).Clicked() {
					r.readerEvent(frame, ReaderIntent{Mode: "find.move", Direction: "previous"}, "button")
				}
				if r.readerButton(c, "down", r.frame.Text("下一个匹配")).Clicked() {
					r.readerEvent(frame, ReaderIntent{Mode: "find.move", Direction: "next"}, "button")
				}
			})
		})
	})
}
func (r *Runtime) goToPanel(c *ui.Context, bar ui.Element, g *stdreader.GoToLineBar, frame readerFrame) {
	t := c.Theme()
	bar.Column().Gap(3).Padding(4).Background(t.Surface).Border(1, t.Border).Radius(t.Radius)
	bar.Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(3).AlignItems(ui.Center).Children(func() {
			key := frame.detail.GoToKey
			edit := viewui.TextInput(c, key, frame.detail.ReaderToken, *g.Text(), viewui.TextDecoration{Decorated: frame.console.Style.InputDecorated, Border: frame.console.Style.InputBorder})
			input := edit.Element.Grow(1).MinWidth(0).Padding(3, 4).Background(t.Background).Border(1, t.Border).Radius(3).FontSize(t.FontSize - 1).Label(r.frame.Text("跳转到行")).Placeholder(fmt.Sprintf("1–%d", g.LineCount()))
			r.report.Inputs = append(r.report.Inputs, Input{key, input})
			input.AutoFocus()
			r.readerField(c, frame, "goto", edit.Value, input)
			if r.readerButton(c, "close", r.frame.Text("关闭文件跳行")).Clicked() {
				r.readerEvent(frame, ReaderIntent{Mode: "goto.close"}, "button")
			}
		})
		status, valid := g.Status(r.frame.Text("当前 %d 行 · %d 列   共 %d 行"), r.frame.Text("请输入有效位置（1–%d 行）"))
		color := t.TextMuted
		if !valid {
			color = t.Danger
		}
		ui.Text(c, status).FontSize(11).TextColor(color).SingleLine().Ellipsis("…").FillWidth().Tooltip(status)
	})
}
func (r *Runtime) bodyView(c *ui.Context, frame logview.Snapshot) ui.Element {
	d := frame.Detail()
	body := frame.Body()
	if !d.Loaded {
		body.Reading.FindOpen, body.Reading.GoToOpen = false, false
	}
	key := d.ReaderToken
	if r.editors == nil {
		r.editors = map[string]*stdreader.State{}
		r.readerVersion = map[string]uint64{}
		r.bodyFocus = map[string]uint64{}
	}
	ed := r.editors[key]
	if ed == nil {
		buffer := editor.NewBuffer(body.Text)
		buffer.SetLanguage(editor.LanguageFor("log.txt"))
		ed = &stdreader.State{State: editor.State{Buffer: buffer, ReadOnly: true, NoScrollPastEnd: true, NoFolding: true, NoIndentGuides: true}}
		ed.RestoreReading(body.Reading)
		r.editors[key] = ed
		r.readerVersion[key] = d.ReaderVersion
	} else if r.readerVersion[key] != d.ReaderVersion {
		ed.RestoreReading(body.Reading)
		if d.Reveal {
			ed.SetSelections(body.Reading.Selections...)
		}
		r.readerVersion[key] = d.ReaderVersion
	}
	ed.SoftWrap = d.Wrap
	theme := body.Theme
	ed.Theme = &theme
	ed.Font = ui.Font{Family: "monospace", Size: 12}
	ed.Label = frame.Text("命令输出内容")
	if d.BodyFocusSerial != 0 && r.bodyFocus[key] != d.BodyFocusSerial {
		ed.RequestFocus()
		r.bodyFocus[key] = d.BodyFocusSerial
	}
	binding := readerFrame{frame.Values(), d}
	ed.Bindings = []editor.Binding{{Mods: ui.Cmd | ui.Alt, Key: ui.KeyF, Command: editor.NoCommand}, {Mods: ui.Cmd | ui.Shift, Key: ui.KeyH, Command: editor.NoCommand}, {Mods: ui.Cmd, Key: ui.KeyE, Command: editor.NoCommand}, {Mods: ui.Cmd | ui.Alt, Key: ui.KeyL, Command: editor.NoCommand}, {Mods: ui.Cmd, Key: ui.KeyF, Command: editor.NoCommand}, {Mods: ui.Cmd, Key: ui.KeyG, Command: editor.NoCommand}, {Mods: ui.Cmd | ui.Shift, Key: ui.KeyG, Command: editor.NoCommand}, {Mods: ui.Ctrl, Key: ui.KeyG, Command: editor.NoCommand}}
	ed.OnInput = func(event ui.InputEvent) bool { return r.readerShortcut(binding, ed.SnapshotReading(), event) }
	root := ui.Column(c).MinWidth(0).MinHeight(0)
	root.Children(func() {
		dock := ui.Column(c).FillWidth().MinWidth(0).Shrink(0)
		ed.RenderFindBar = func(c *ui.Context, anchor ui.Element, f *stdreader.FindBar) {
			anchor.Size(0, 0).PassThrough()
			dock.Children(func() {
				bar := ui.Column(c).Key("find:" + key).FillWidth().MinWidth(0).Role(ui.RoleToolbar)
				r.findPanel(c, bar, f, binding)
			})
		}
		ed.RenderGoToLine = func(c *ui.Context, anchor ui.Element, g *stdreader.GoToLineBar) {
			anchor.Size(0, 0).PassThrough()
			dock.Children(func() {
				bar := ui.Column(c).Key("goto:" + key).FillWidth().MinWidth(0).Role(ui.RoleDialog)
				r.goToPanel(c, bar, g, binding)
			})
		}
		stdreader.View(c, ed).Grow(1).FillWidth().MinHeight(0)
	})
	r.report.HasBody = d.Loaded
	r.report.Body = BodyReading{Identity: key, Version: d.ReaderVersion, Reading: ed.SnapshotReading(), Focused: ed.Focused()}
	return root
}
func (r *Runtime) Detail(c *ui.Context, frame logview.Snapshot) Report {
	r.frame = frame
	v, d := frame.Values(), frame.Detail()
	if r.detailScene != d.Scene {
		r.detailScene = d.Scene
		r.editors = nil
		r.readerVersion = nil
		r.bodyFocus = nil
	}
	c = c.Key(d.Scene)
	open := d.Open
	ui.Modal(c, &open, func() {
		c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyK, func() {
			r.report.Actions = append(r.report.Actions, Action{Kind: logview.OpenCommands, Scene: v.Scene, Token: v.Token, DetailScene: d.Scene, ReaderToken: d.ReaderToken, Source: "shortcut"})
		})
		w, h := c.Size()
		ui.Column(c).Width(min(float32(1080), max(float32(240), w-40))).Height(min(float32(700), max(float32(200), h-40))).Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, frame.Text("Git 命令与输出")).FontSize(15).Bold().MinWidth(0).Grow(1)
				if r.button(c, "code", frame.Text("命令与状态")).Tooltip(frame.Text("命令与状态") + " · ⌘⇧K").Clicked() {
					r.emit(logview.OpenCommands, "", "", "button", false)
				}
				copyRecord := func() bool {
					if w < 590 {
						return r.button(c, "copy", frame.Text("复制整条记录")).Clicked()
					}
					return ui.Button(c.Key(d.Token+":"+d.ReaderToken+":copy-record"), frame.Text("复制记录")).Label(frame.Text("复制整条记录")).Clicked()
				}
				if copyRecord() {
					r.emit(logview.Copy, "", "record", "button", false)
				}
				r.menu(c, "detail-export", frame.Text("导出"), logview.Export, "", []logview.Choice{{Value: "record", Label: frame.Text("导出此记录 JSON"), Disabled: d.ExportBusy}, {Value: "section", Label: frame.Text("导出当前分区原始内容"), Disabled: d.ExportBusy || !d.HasOutput}}, "")
				if r.button(c.Key(v.Token+":detail.close"), "close", frame.Text("关闭命令详情")).Clicked() {
					r.emit(logview.CloseDetail, "", "", "button", false)
				}
			})
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				r.level(c, d.Level, d.Color)
				ui.Text(c, d.Summary).FontSize(11).FillWidth().TextColor(d.Color)
			})
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				sections := []string{"command", "stdin", "stdout", "stderr"}
				names := []string{frame.Text("命令"), "stdin", "stdout", "stderr"}
				index := 0
				for i, key := range sections {
					if key == d.Section {
						index = i
					}
				}
				if ui.Tabs(c.Key(d.Token+":"+d.ReaderToken+":sections"), &index, names...).Changed() && index >= 0 && index < len(sections) {
					r.emit(logview.Section, "", sections[index], "button", false)
				}
				ui.Spacer(c).Grow(1)
				wrap := d.Wrap
				if ui.Checkbox(c.Key(d.Token+":wrap"), &wrap, frame.Text("自动换行")).Changed() {
					r.emit(logview.Wrap, "", "", "button", wrap)
				}
				if r.button(c, "search", frame.Text("搜索输出")).Disabled(!d.Loaded).Clicked() {
					r.readerEvent(readerFrame{v, d}, ReaderIntent{Mode: "find", Query: "", HasQuery: true}, "button")
				}
				copySection := func() bool {
					if w < 590 {
						return r.button(c, "copy", frame.Text("复制当前分区")).Clicked()
					}
					return ui.Button(c.Key(d.Token+":"+d.ReaderToken+":copy-section"), frame.Text("复制分区")+" · "+names[index]).Label(frame.Text("复制当前分区")).Clicked()
				}
				if copySection() {
					r.emit(logview.Copy, "", "section", "button", false)
				}
			})
			if d.EmptyBody {
				ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Padding(12).Children(func() {
					ui.Text(c, d.Note).Role(ui.RoleStatus).FontSize(12).TextColor(c.Theme().TextMuted)
				})
				return
			}
			if d.Note != "" {
				ui.Text(c, d.Note).FontSize(11).FillWidth().TextColor(c.Theme().TextMuted)
			}
			r.bodyView(c.Key(d.ReaderToken), frame).FillWidth().Grow(1).MinHeight(0)
		})
	})
	if d.Open && !open {
		r.emit(logview.CloseDetail, "", "", "internal", false)
	}
	return r.drain()
}
func (r *Runtime) BodyReading(identity string) (BodyReading, bool) {
	if r == nil {
		return BodyReading{}, false
	}
	ed := r.editors[identity]
	if ed == nil {
		return BodyReading{}, false
	}
	return BodyReading{Identity: identity, Version: r.readerVersion[identity], Reading: ed.SnapshotReading(), Focused: ed.Focused()}, true
}

func (r *Runtime) FocusBody(scene, identity string, version uint64) bool {
	if r == nil || r.detailScene != scene || r.readerVersion[identity] != version {
		return false
	}
	d := r.frame.Detail()
	if !d.Open || !d.Loaded || d.ReaderToken != identity {
		return false
	}
	ed := r.editors[identity]
	if ed == nil {
		return false
	}
	ed.RequestFocus()
	return true
}
