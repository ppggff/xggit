package commandui

import (
	"github.com/egoist/mygo/ui"
	"strconv"
	"time"
	"xggit/internal/commandview"
	"xggit/internal/viewui"
)

func (r *Runtime) Panel(c *ui.Context, frame commandview.Snapshot) Report {
	p := &r.panel
	p.frame = frame
	v := frame.Values()
	panel := v.Panel
	p.retainBodies(panel.Scene, v.LiveBodies)
	p.focus.Begin(c, panel.Scene)
	defer p.focus.End()
	if p.scene != panel.Scene || p.scrollVersion != panel.Reading.Version {
		p.scroll.X, p.scroll.Y = panel.Reading.X, panel.Reading.Y
		p.scene, p.scrollVersion = panel.Scene, panel.Reading.Version
	}
	c = c.Key(panel.Scene)
	if panel.Running {
		c.After(time.Second)
	}
	bind := func(kind commandview.ActionKind) Action {
		return Action{Scene: panel.Scene, Kind: kind, Token: panel.Gesture(kind)}
	}
	send := func(kind commandview.ActionKind, target, source string, enabled bool) {
		p.action(bind(kind), kind, "", "", target, "", source, enabled)
	}
	open := panel.Open
	ui.Modal(c, &open, func() {
		w, h := c.Size()
		ui.Column(c).Width(min(float32(1080), max(float32(240), w-40))).Height(min(float32(740), max(float32(220), h-40))).Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, frame.Text("命令与状态")).FontSize(15).Bold().Grow(1)
				if p.iconButton(c, panel.Gesture(commandview.OpenLibrary)+":library", "toc", frame.Text("命令库")).Clicked() {
					send(commandview.OpenLibrary, panel.CommandID, "button", false)
				}
				if ui.Button(c.Key(panel.Gesture(commandview.QueryState)+":query"), frame.Text("查询 UI 状态")).Clicked() {
					send(commandview.QueryState, "", "button", false)
				}
				if p.iconButton(c, panel.Gesture(commandview.CopyResult)+":copy", "copy", frame.Text("复制命令结果")).Disabled(!panel.HasResult).Clicked() {
					send(commandview.CopyResult, "", "button", false)
				}
				if p.iconButton(c, panel.Gesture(commandview.ClosePanel)+":close", "close", frame.Text("关闭")).Clicked() {
					send(commandview.ClosePanel, "", "button", false)
				}
			})
			selection := bind(commandview.SelectCommand)
			p.menu(c, selection.Token+":command", panel.CommandLabel, frame.Text("选择命令"), panel.CommandID, panel.Commands, selection).FillWidth().Justify(ui.Start)
			if len(panel.Fields) > 0 {
				ui.Scroll(c).TrackScroll(&p.scroll).FillWidth().MaxHeight(240).Children(func() {
					ui.Column(c).FillWidth().Gap(5).Children(func() {
						for _, field := range panel.Fields {
							ui.Row(c.Key(field.Name)).FillWidth().MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, field.Title).Width(120).Shrink(0).FontSize(12)
								editBase := bind(commandview.EditField)
								editBase.Name, editBase.Target = field.Name, panel.CommandID
								fieldKey := editBase.Token + ":" + field.Name
								if field.Kind == "boolean" {
									on, _ := strconv.ParseBool(field.Value)
									input := ui.Checkbox(c.Key(fieldKey), &on, "").Label(field.Label)
									input = p.focus.Bind(c, input, "field:"+field.Name, true)
									if input.Changed() {
										p.action(editBase, commandview.EditField, field.Name, strconv.FormatBool(on), panel.CommandID, "", "button", false)
									}
								} else if len(field.Choices) > 0 {
									menuWidth := float32(92)
									for _, option := range field.Choices {
										measured, _ := c.MeasureText(0, ui.Span{Text: option.Label, Size: c.Theme().FontSize})
										menuWidth = max(menuWidth, measured+40)
									}
									p.menu(c, fieldKey, choiceLabel(field.Choices, field.Value), field.Label, field.Value, field.Choices, editBase).Width(menuWidth).Shrink(1).MinWidth(0)
								} else {
									key := "commands/argument/" + field.Name
									edit := viewui.TextInput(c, key, field.Lifetime, field.Value, viewui.TextDecoration{Decorated: v.Style.InputDecorated, Border: v.Style.InputBorder})
									input := edit.Element.Grow(1).MinWidth(0).Label(field.Label)
									p.report.Inputs = append(p.report.Inputs, Input{key, input})
									if input.Changed() {
										p.action(editBase, commandview.EditField, field.Name, edit.Value, panel.CommandID, "", "button", false)
									}
									if len(field.Suggestions) > 0 {
										p.menu(c, fieldKey+":suggest", frame.Text("选择"), frame.Text("选择"), "", field.Suggestions, editBase).Width(60)
									}
								}
							})
						}
					})
				})
			}
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, panel.Scope).Tooltip(panel.Scope).FontSize(11).SingleLine().Ellipsis("…").MinWidth(0).Grow(1)
				if panel.Disabled != "" {
					ui.Text(c, panel.Disabled).TextColor(c.Theme().TextMuted).FontSize(11).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(panel.Disabled)
				}
				if p.primary(c, panel.Gesture(commandview.Execute)+":execute", frame.Text("执行命令"), v.Style).Disabled(panel.Disabled != "" || panel.Running).Clicked() {
					send(commandview.Execute, panel.CommandID, "button", false)
				}
			})

			if panel.Caption != "" {
				ui.Text(c, panel.Caption).SingleLine().Ellipsis("…").FontSize(11).TextColor(c.Theme().TextMuted)
			}
			if panel.Error != "" {
				ui.Text(c, panel.Error).FillWidth().SingleLine().Ellipsis("…").FontSize(11).TextColor(c.Theme().Warning)
			}
			if panel.Sequence != "" {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, panel.Sequence).FontSize(11).TextColor(c.Theme().TextMuted).Grow(1)
					if panel.SequenceRunning && p.iconButton(c, panel.Gesture(commandview.CancelSequence), "close", frame.Text("取消组合运行")).Clicked() {
						send(commandview.CancelSequence, panel.SequenceID, "button", false)
					}
				})
			}
			if panel.CurrentStep != "" {
				ui.Text(c, panel.CurrentStep).FillWidth().SingleLine().Ellipsis("…").FontSize(11).TextColor(c.Theme().TextMuted)
			}
			if panel.OutputLimited {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					label, icon := "显示完整结果", "expand"
					if panel.OutputExpanded {
						label, icon = "收起结果", "collapse"
					}
					if p.iconButton(c, panel.Gesture(commandview.ExpandOutput)+":expand", icon, frame.Text(label)).Clicked() {
						send(commandview.ExpandOutput, "", "button", !panel.OutputExpanded)
					}
					if panel.OutputHint != "" {
						ui.Text(c, panel.OutputHint).FontSize(11).TextColor(c.Theme().TextMuted).Grow(1).MinWidth(0)
					}
				})
			}
			if v.Output.Loaded {
				p.bodyView(c, v.Output, panel.Scene, panel.Gesture(commandview.ReaderAction), v.Style).Grow(1).FillWidth().MinHeight(0)
			} else {
				ui.Spacer(c).Grow(1)
			}
		})
	})
	if panel.Open && !open {
		send(commandview.ClosePanel, "", "internal", false)
	}
	p.report.PanelReading = commandview.Reading{X: p.scroll.X, Y: p.scroll.Y, Version: p.scrollVersion}
	return p.drain()
}
