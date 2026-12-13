package commandui

import "xggit/internal/stdreader"

import (
	"fmt"
	"github.com/egoist/mygo/ui"

	"unicode/utf8"
	"xggit/internal/commandview"
	"xggit/internal/viewui"
)

type readerFrame struct {
	scene, token, draftToken string
	body                     commandview.Body
	style                    commandview.Style
}

func (r *pane) readerEvent(frame readerFrame, intent ReaderIntent, source string) {
	r.report.Actions = append(r.report.Actions, Action{Kind: commandview.ReaderAction, DraftToken: frame.draftToken, Scene: frame.scene, Token: frame.token, Identity: frame.body.Identity, Lifetime: frame.body.Lifetime, Source: source, Reader: intent})
}

func (r *pane) readerShortcut(frame readerFrame, reading stdreader.ReadingState, event ui.InputEvent) bool {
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
func (r *pane) readerButton(c *ui.Context, frame readerFrame, name, label string) ui.Element {
	d := frame.body
	b := ui.ButtonBase(c.Key(fmt.Sprintf("%s:%s", d.Identity, name))).Size(20, 20).Shrink(0).Radius(3).KeepFocus().Role(ui.RoleButton).Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(c.Theme().SurfaceHover)
	}
	return b.Children(func() { r.icon(c, name).Size(12, 12).TextColor(c.Theme().Text) })
}
func (r *pane) readerField(c *ui.Context, frame readerFrame, kind, value string, input ui.Element) {
	composing := ui.Local(input, "reader-field-composing", func() bool { return false })
	if frame.body.FocusSerial != 0 && frame.body.FocusKind == kind {
		input.Focus().SetTextSelection(0, utf8.RuneCountInString(value))
		r.report.FocusConsumed, r.report.FocusIdentity = frame.body.FocusSerial, frame.body.Identity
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
				body := r.readers[frame.body.Lifetime]
				if body != nil {
					r.readerShortcut(frame, body.editor.SnapshotReading(), ui.InputEvent{Kind: ui.InputKeyDown, Mods: mods, Key: keyCode})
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
func (r *pane) findPanel(c *ui.Context, bar ui.Element, f *stdreader.FindBar, frame readerFrame) {
	t := c.Theme()
	bar.Column().Gap(3).Padding(4).Background(t.Surface).Border(1, t.Border).Radius(t.Radius)
	bar.Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(3).AlignItems(ui.Center).Children(func() {
			key := frame.body.FindKey
			edit := viewui.TextInput(c, key, frame.body.Identity, *f.Query(), viewui.TextDecoration{Decorated: frame.style.InputDecorated, Border: frame.style.InputBorder})
			input := edit.Element.Grow(1).MinWidth(0).Padding(3, 4).Background(t.Background).Border(1, t.Border).Radius(3).FontSize(t.FontSize - 1).Placeholder(r.frame.Text("查找文本")).Label(r.frame.Text("查找文本"))
			r.report.Inputs = append(r.report.Inputs, Input{key, input})
			input.AutoFocus()
			r.readerField(c, frame, "find", edit.Value, input)
			if r.readerButton(c, frame, "close", r.frame.Text("关闭文件内查找")).Clicked() {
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
				if r.readerButton(c, frame, "up", r.frame.Text("上一个匹配")).Clicked() {
					r.readerEvent(frame, ReaderIntent{Mode: "find.move", Direction: "previous"}, "button")
				}
				if r.readerButton(c, frame, "down", r.frame.Text("下一个匹配")).Clicked() {
					r.readerEvent(frame, ReaderIntent{Mode: "find.move", Direction: "next"}, "button")
				}
			})
		})
	})
}
func (r *pane) goToPanel(c *ui.Context, bar ui.Element, g *stdreader.GoToLineBar, frame readerFrame) {
	t := c.Theme()
	bar.Column().Gap(3).Padding(4).Background(t.Surface).Border(1, t.Border).Radius(t.Radius)
	bar.Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Gap(3).AlignItems(ui.Center).Children(func() {
			key := frame.body.GoToKey
			edit := viewui.TextInput(c, key, frame.body.Identity, *g.Text(), viewui.TextDecoration{Decorated: frame.style.InputDecorated, Border: frame.style.InputBorder})
			input := edit.Element.Grow(1).MinWidth(0).Padding(3, 4).Background(t.Background).Border(1, t.Border).Radius(3).FontSize(t.FontSize - 1).Label(r.frame.Text("跳转到行")).Placeholder(fmt.Sprintf("1–%d", g.LineCount()))
			r.report.Inputs = append(r.report.Inputs, Input{key, input})
			input.AutoFocus()
			r.readerField(c, frame, "goto", edit.Value, input)
			if r.readerButton(c, frame, "close", r.frame.Text("关闭文件跳行")).Clicked() {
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
