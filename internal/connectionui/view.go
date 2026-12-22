// Package connectionui owns native controls for opening repositories and catalog
// management. Finite reports are its only business-facing output.
package connectionui

import "xggit/internal/stdwidgets"

import (
	"github.com/egoist/mygo/ui"
	"strconv"
	"xggit/internal/connectionview"
	"xggit/internal/viewui"
)

type Action struct {
	Kind                                               connectionview.ActionKind
	Scene, PanelToken, DraftToken, Name, Value, Source string
}
type Input struct {
	Key     string
	Element ui.Element
}
type Report struct {
	Actions    []Action
	Inputs     []Input
	HasReading bool
	Reading    connectionview.Reading
}
type Runtime struct {
	frame                       connectionview.Snapshot
	report                      Report
	list                        ui.ListState
	scroll                      ui.ScrollState
	mounted                     bool
	browserReveal               string
	confirmedKey, catalogReveal string
	focusedField                string
	scene                       string
	version                     uint64
}

func New() *Runtime { return &Runtime{} }
func (r *Runtime) emit(kind connectionview.ActionKind, name, value string) {
	v := r.frame.Values()
	r.report.Actions = append(r.report.Actions, Action{kind, v.Scene, v.PanelToken, v.DraftToken, name, value, "button"})
}
func (r *Runtime) drain() Report { report := r.report; r.report = Report{}; return report }
func (r *Runtime) quiet(c *ui.Context, label string) ui.Element {
	b := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).Padding(3, 5).Radius(3).TextColor(c.Theme().TextMuted)
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	return b.Children(func() {
		ui.Text(c, label).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).FontSize(11)
	})
}
func (r *Runtime) primary(c *ui.Context, label string) ui.Element {
	b := ui.PrimaryButton(c, label)
	s := r.frame.Values().Style
	if s.PrimaryDecorated {
		color := s.Primary
		if b.Hovered() {
			color = s.PrimaryHover
		}
		if b.Pressed() {
			color = s.PrimaryPressed
		}
		b.Background(color).TextColor(s.PrimaryText)
	}
	return b
}
func (r *Runtime) iconButton(c *ui.Context, name, label string) ui.Element {
	b := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).Tooltip(label).Size(26, 24).Shrink(0).Radius(3)
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	return b.Children(func() {
		icon := r.frame.Icon(name)
		ui.Icon(c, icon.Image).Size(14, 14).Shrink(0).TextColor(icon.Color)
	})
}
func (r *Runtime) row(c *ui.Context, label string, body func()) {
	ui.Row(c).FillWidth().MinWidth(0).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Width(155).Shrink(0).FontSize(12)
		ui.Row(c).MinWidth(0).Grow(1).Gap(6).AlignItems(ui.Center).Children(body)
	})
}
func (r *Runtime) input(c *ui.Context, field connectionview.Field) ui.Element {
	style := r.frame.Values().Style
	edit := viewui.TextInput(c, field.InputKey, field.Lifetime, field.Value, viewui.TextDecoration{Decorated: style.InputDecorated, Border: style.InputBorder})
	r.report.Inputs = append(r.report.Inputs, Input{field.InputKey, edit.Element})
	if edit.Element.Changed() {
		r.emit(connectionview.EditField, field.Name, edit.Value)
	}
	return edit.Element.Label(field.Caption).Placeholder(field.Placeholder).Tooltip(field.Tooltip)
}
func (r *Runtime) menu(c *ui.Context, key, label string, kind connectionview.ActionKind, name string, choices []connectionview.Choice, selected string) ui.Element {
	v := r.frame.Values()
	b := ui.MenuButton(c.Key(v.PanelToken+":"+v.DraftToken+":"+key), label, func(m *ui.Menu) {
		for _, choice := range choices {
			if m.Item(choice.Label).Checked(choice.Value == selected).Disabled(choice.Disabled).Chosen() {
				r.report.Actions = append(r.report.Actions, Action{kind, v.Scene, v.PanelToken, v.DraftToken, name, choice.Value, "menu"})
			}
		}
	}).Label(label).Height(24).Padding(2, 7).Gap(4).AlignItems(ui.Center).Justify(ui.SpaceBetween)
	if v.Style.MenuDecorated {
		b.Border(1, v.Style.MenuBorder)
	}
	return b
}
func (r *Runtime) field(c *ui.Context, field connectionview.Field) {
	c = c.Key(field.Name)
	switch field.Kind {
	case connectionview.TextField:
		input := r.input(c, field).MinWidth(0).Grow(1)
		if field.Invalid {
			input.Border(1, c.Theme().Danger)
			if field.Error != "" {
				r.fieldError(c, input, field.Error)
			}
		}
		if input.Focused() {
			if r.focusedField != field.InputKey {
				input.ScrollIntoView()
			}
			r.focusedField = field.InputKey
		} else if r.focusedField == field.InputKey {
			r.focusedField = ""
		}
		if field.Browse {
			v := r.frame.Values()
			if r.quiet(c.Key(v.DraftToken+":browse"), r.frame.Text("浏览…")).Shrink(0).Clicked() {
				r.emit(connectionview.BrowseCatalogPath, "", "")
			}
		} else {
			input.FillWidth()
		}
	case connectionview.MenuField:
		b := r.menu(c, field.Name, field.Caption, connectionview.EditField, field.Name, field.Choices, field.Value).Disabled(field.Disabled)
		if field.Accessible != "" {
			b.Label(field.Accessible)
		}
		if field.Fill {
			b.FillWidth()
		}
	case connectionview.ToggleField:
		value := field.Value == "true"
		if ui.Checkbox(c.Key(field.Value), &value, field.Caption).Disabled(field.Disabled).Changed() {
			r.emit(connectionview.EditField, field.Name, strconv.FormatBool(value))
		}
	}
}

func (r *Runtime) invalidField() bool {
	for _, field := range r.frame.Fields() {
		if field.Invalid {
			return true
		}
	}
	return false
}

// fieldError puts the reason inside its field, so no row moves when it appears.
func (r *Runtime) fieldError(c *ui.Context, input ui.Element, message string) {
	width, _ := c.MeasureText(0, ui.Span{Text: message, Size: 11})
	width = min(float32(int(width)+1)+1, input.Bounds().W*.6)
	input.PaddingEnd(width + 12)
	ui.Text(c, message).Absolute().Right(8).Top(4).Width(width).FontSize(11).SingleLine().Ellipsis("…").
		TextAlign(ui.End).TextColor(c.Theme().Danger).PassThrough().Role(ui.RoleStatus)
}
func (r *Runtime) fields(c *ui.Context) {
	for _, field := range r.frame.Fields() {
		if field.Standalone {
			r.field(c, field)
		} else {
			r.row(c, field.Label, func() { r.field(c, field) })
		}
		r.menus(c, field.Name, false)
	}
}
func (r *Runtime) menus(c *ui.Context, after string, last bool) {
	for _, menu := range r.frame.Menus() {
		if menu.AfterField == after && menu.AfterFields == last {
			r.menu(c, menu.Key, menu.Label, menu.Kind, "", menu.Choices, "").FillWidth()
		}
	}
}

func (r *Runtime) job(c *ui.Context, j connectionview.Job) {
	if j.Busy {
		ui.Row(c).Padding(3, 7).Gap(8).Children(func() {
			ui.Text(c, r.frame.Text("读取中…")).TextColor(c.Theme().TextMuted)
			if j.Cancel && ui.Button(c.Key(j.Identity), r.frame.Text("取消")).Clicked() {
				r.emit(connectionview.CancelJob, "", j.Identity)
			}
		})
	}
	if j.Error != "" {
		ui.Text(c, j.Error).SingleLine().Ellipsis("…").FillWidth().TextColor(c.Theme().Danger).Padding(5).Tooltip(j.ErrorDetail)
	}
}
func (r *Runtime) SSH(c *ui.Context, frame connectionview.Snapshot) Report {
	r.frame = frame
	v := frame.Values()
	c = c.Key(v.Scene)
	open := v.Open
	windowWidth, windowHeight := c.Size()
	// Keep a common footer position while switching between SSH strategies.
	// The optional saved connections menu takes one extra field row.
	preferred := float32(404)
	if len(frame.Menus()) > 0 {
		preferred += 34
	}
	ui.Modal(c, &open, func() {
		ui.Column(c).Width(540).MaxWidth(max(float32(260), windowWidth-48)).Height(min(preferred, max(float32(180), windowHeight-44))).Gap(9).Children(func() {
			ui.Text(c, frame.Text("打开 SSH 仓库")).FontSize(20).Bold().Shrink(0)
			ui.Scroll(c.Key("ssh-fields")).FillWidth().Grow(1).MinHeight(0).Children(func() {
				ui.Column(c).FillWidth().MinWidth(0).Gap(10).Children(func() {
					ui.Column(c).FillWidth().Gap(4).Children(func() {
						ui.Text(c, frame.Text("xggit 使用系统 SSH 配置。请先配置公钥登录，再测试连接。")).FontSize(12).FillWidth().TextColor(c.Theme().TextMuted)
						if ui.Link(c.Key("ssh-setup"), frame.Text("SSH 配置说明"), "").TextColor(v.Style.LinkText).Underline().Clicked() {
							r.emit(connectionview.OpenSSHHelp, "", "")
						}
					})
					ui.Column(c).FillWidth().Gap(10).Disabled(v.OpenJob.Busy).Children(func() { r.fields(c); r.menus(c, "", true) })
				})
			})
			r.job(c, v.ProbeJob)
			if v.ProbeVersion != "" {
				ui.Text(c, v.ProbeVersion).TextColor(c.Theme().TextMuted)
			}
			r.job(c, v.OpenJob)
			if v.Validation != "" {
				ui.Text(c, v.Validation).FontSize(11).TextColor(c.Theme().Danger).FillWidth().SingleLine().Ellipsis("…").Tooltip(v.Validation)
			} else if !v.ProbeJob.Busy && !v.OpenJob.Busy && v.OpenDisabled && !r.invalidField() {
				hint := frame.Text("填写远程绝对路径后可打开仓库")
				if v.ProbeDisabled {
					hint = frame.Text("输入主机后可测试连接")
				}
				ui.Text(c, hint).FontSize(11).TextColor(c.Theme().TextMuted).FillWidth()
			}
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
				if ui.Button(c, frame.Text("取消")).Clicked() {
					r.emit(connectionview.CloseSSH, "", "")
				}
				if r.quiet(c.Key(v.DraftToken+":probe"), frame.Text("测试连接")).Disabled(v.ProbeDisabled).Clicked() {
					r.emit(connectionview.ProbeSSH, "", "")
				}
				if r.primary(c.Key(v.DraftToken+":open"), frame.Text("打开")).Disabled(v.OpenDisabled).Clicked() {
					r.emit(connectionview.OpenSSH, "", "")
				}
			})
		})
	})
	if v.Open && !open {
		r.emit(connectionview.CloseSSH, "", "")
		r.report.Actions[len(r.report.Actions)-1].Source = "internal"
	}
	return r.drain()
}
func (r *Runtime) Welcome(c *ui.Context, frame connectionview.Snapshot) Report {
	r.frame = frame
	v := frame.Values()
	c = c.Key(v.Scene)
	w, h := c.Size()
	width := min(float32(500), max(240, w-48))
	ui.Column(c).Fill().Center().Gap(14).Children(func() {
		ui.Text(c, frame.Text("浏览代码的来路")).FontSize(28).Bold()
		ui.Row(c).Width(width).Gap(8).Children(func() {
			fields := frame.Fields()
			if len(fields) > 0 {
				input := r.input(c, fields[0]).Grow(1).MinWidth(0)
				if input.Submitted() {
					r.emit(connectionview.OpenLocal, "", "")
				}
			}
			if r.primary(c.Key(v.DraftToken+":open"), frame.Text("打开")).Clicked() {
				r.emit(connectionview.OpenLocal, "", "")
			}
		})
		if r.quiet(c, frame.Text("仓库管理")).Clicked() {
			r.emit(connectionview.OpenCatalog, "", "")
		}
		rows := frame.Rows()
		if len(rows) > 0 {
			ui.Column(c).Width(width).Gap(5).Children(func() {
				ui.Text(c, frame.Text("我的仓库")).FontSize(11).TextColor(c.Theme().TextMuted)
				ui.Scroll(c).FillWidth().MaxHeight(max(68, h*.45)).Children(func() {
					ui.Column(c).FillWidth().Gap(3).Children(func() {
						for _, row := range rows {
							button := ui.ButtonBase(c.Key(v.RowsToken+":"+row.ID)).Role(ui.RoleButton).Label(row.Name).Tooltip(row.Detail).FillWidth().Padding(6, 8).Radius(4)
							if button.Hovered() || button.FocusVisible() {
								button.Background(c.Theme().SurfaceHover)
							}
							button.Children(func() {
								ui.Column(c).FillWidth().MinWidth(0).Gap(2).Children(func() {
									ui.Text(c, row.Name).Bold().FillWidth().SingleLine().Ellipsis("…")
									if row.Detail != "" && row.Detail != row.Name {
										ui.Text(c, row.Detail).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").FillWidth().FontSize(11)
									}
								})
							})
							if button.Clicked() {
								kind := connectionview.ActivateRow
								if !v.Available {
									kind = connectionview.OpenRecentLocal
								}
								r.emit(kind, "", row.ID)
							}
						}
					})
				})
			})
		}
	})
	return r.drain()
}

func (r *Runtime) catalogList(c *ui.Context) {
	v := r.frame.Values()
	rows := r.frame.Rows()
	selected := -1
	for i, row := range rows {
		if row.ID == v.Selected {
			selected = i
		}
	}
	if len(rows) == 0 {
		label := "没有匹配的配置"
		if v.ProfileKind == "" {
			label = "没有匹配的仓库"
		}
		ui.Text(c, r.frame.Text(label)).TextColor(c.Theme().TextMuted).FontSize(12).Padding(6, 8)
		return
	}
	reveal := v.Scene + ":" + v.Section + ":" + v.Selected
	if r.catalogReveal == reveal && selected >= 0 {
		r.list.ScrollIntoView(selected)
		r.catalogReveal = ""
	}
	r.list.Selected = &selected
	r.list.Key = func(i int) any { return v.RowsToken + ":" + rows[i].ID }
	var list ui.Element
	viewui.ListHover(c, v.NoRowHover).Fill().Children(func() {
		list = ui.List(c, &r.list, len(rows), func(i int) {
			row := rows[i]
			ui.Column(c).FillWidth().MinWidth(0).Padding(5, 9).Gap(2).Children(func() {
				if v.Section == "connections" || v.Section == "executions" {
					if v.Query != "" {
						viewui.MatchedText(c, row.Name, v.Query, 12, true).FillWidth()
					} else {
						ui.Text(c, row.Name).Bold().SingleLine().Ellipsis("…").FillWidth().Tooltip(row.Name)
					}
				} else {
					ui.Row(c).FillWidth().MinWidth(0).Gap(5).AlignItems(ui.Center).Children(func() {
						marker := ""
						if row.Favorite {
							marker = "★"
						}
						ui.Text(c, marker).Width(14).TextColor(c.Theme().Focus)
						ui.Text(c, row.Name).Bold().SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Tooltip(row.Name)
						if row.Group != "" {
							ui.Text(c, row.Group).SingleLine().Ellipsis("…").MaxWidth(105).Tooltip(row.Group).TextColor(c.Theme().TextMuted).FontSize(11)
						}
						if row.Archived {
							ui.Text(c, r.frame.Text("已归档")).FontSize(10).TextColor(c.Theme().TextMuted).Shrink(0)
						} else if row.Active {
							ui.Text(c, r.frame.Text("已打开")).FontSize(10).TextColor(c.Theme().Focus).Shrink(0)
						}
					})
				}
				var detail ui.Element
				if v.ProfileKind != "" && v.Query != "" {
					detail = viewui.MatchedText(c.Key("location"), row.Detail, v.Query, 11, true).FillWidth()
				} else {
					detail = viewui.MiddleText(c.Key("location"), row.Detail, 11).TextColor(c.Theme().TextMuted)
				}
				if v.Section != "connections" && v.Section != "executions" {
					detail.Padding(0, 0, 0, 19)
				}
			})
		}).Fill().Disabled(v.Busy)
	})

	label := "仓库目录列表"
	if v.Section == "connections" || v.Section == "executions" {
		label = "共享配置列表"
	}
	list.Label(r.frame.Text(label))
	if selected >= 0 && selected < len(rows) {
		// Keyboard focus stays on the native list, not its noninteractive text.
		list.Tooltip(rows[selected].Name + "\n" + rows[selected].Detail)
	}
	if list.Changed() && selected >= 0 && selected < len(rows) {
		r.emit(connectionview.SelectRow, "", rows[selected].ID)
	}
	if list.Submitted() && selected >= 0 && selected < len(rows) && !rows[selected].Archived && v.Section != "connections" && v.Section != "executions" {
		r.emit(connectionview.ActivateRow, "", rows[selected].ID)
	}

}
func (r *Runtime) catalogEditor(c *ui.Context) {
	v := r.frame.Values()
	// Group zero remains visible while repository-specific actions scroll.
	buttons := r.frame.Buttons()
	actions := func(footer bool) {
		for start := 0; start < len(buttons); {
			end := start + 1
			for end < len(buttons) && buttons[end].Group == buttons[start].Group {
				end++
			}
			if (buttons[start].Group == 0) != footer {
				start = end
				continue
			}
			ui.Row(c).FillWidth().MinWidth(0).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
				if footer && buttons[start].Kind != connectionview.RemoveProfile {
					ui.Box(c).Grow(1)
				}
				for _, button := range buttons[start:end] {
					key := v.PanelToken + ":" + v.DraftToken + ":" + button.Key
					if button.Confirm != "" && !button.Disabled {
						menuKey := key + ":" + v.Scene + ":" + button.Confirm + ":" + button.Description
						b := ui.MenuButton(c.Key(menuKey), button.Label, func(menu *ui.Menu) {
							menu.Item(button.Description).Disabled(true)
							if !menu.Item(button.Confirm).Chosen() {
								r.confirmedKey = menuKey
								return
							}
							if r.confirmedKey == menuKey {
								r.report.Actions = append(r.report.Actions, Action{button.Kind, v.Scene, v.PanelToken, v.DraftToken, "", button.Value, "menu"})
								r.confirmedKey = ""
							}
						}).Label(button.Label).Height(24).Padding(2, 6).Tooltip(button.Description)
						if button.Kind == connectionview.RemoveProfile {
							b.TextColor(c.Theme().Danger)
							ui.Box(c).Grow(1)
						}
						continue
					}
					var b ui.Element
					if button.Primary {
						b = r.primary(c.Key(key), button.Label).MinWidth(56).Height(24)
					} else {
						b = r.quiet(c.Key(key), button.Label)
					}
					if button.Kind == connectionview.RemoveProfile {
						if !button.Disabled {
							b.TextColor(c.Theme().Danger)
						}
						ui.Box(c).Grow(1)
					}
					if button.Reason != "" {
						b.Tooltip(button.Reason)
					}
					if button.Accessible != "" {
						b.Label(button.Accessible)
					}
					if b.Disabled(button.Disabled).Clicked() {
						r.emit(button.Kind, "", button.Value)
					}
				}
				if buttons[start].Kind == connectionview.MoveRepository && v.MoveHint != "" {
					ui.Text(c, v.MoveHint).FontSize(11).TextColor(c.Theme().TextMuted)
				}
			})
			start = end
		}
	}
	ui.Column(c).Fill().MinHeight(0).Gap(8).Disabled(v.EditorDisabled).Children(func() {
		if v.EditorTitle != "" {
			ui.Row(c).FillWidth().MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, v.EditorTitle).Bold().SingleLine().Ellipsis("…").Grow(1).MinWidth(0).Tooltip(v.EditorTitle)
				if v.EditorStatus != "" && !v.Outside {
					ui.Text(c, v.EditorStatus).FontSize(10).TextColor(c.Theme().TextMuted).Shrink(0)
				}
				if v.Dirty {
					ui.Text(c, r.frame.Text("未保存")).FontSize(11).TextColor(c.Theme().Warning).Shrink(0)
				}
				if v.Outside {
					ui.Text(c, r.frame.Text("筛选外")).FontSize(11).TextColor(c.Theme().Warning).Shrink(0)
					if ui.Button(c.Key(v.PanelToken+":show-profile"), r.frame.Text("显示此项")).Shrink(0).Clicked() {
						r.catalogReveal = v.Scene + ":" + v.Section + ":" + v.Selected
						r.emit(connectionview.RevealSelection, "", "")
					}
				}
			})
		}
		if v.Dirty && v.SavedSource != "" {
			viewui.MiddleText(c.Key("saved-source"), r.frame.Text("已保存来源")+" · "+v.SavedSource, 11).TextColor(c.Theme().TextMuted).Shrink(0)
		}
		if v.Dirty && v.DraftPath != "" {
			viewui.MiddleText(c.Key("draft-source"), r.frame.Text("编辑中")+" · "+v.DraftPath, 11).Shrink(0)
		}
		ui.Scroll(c).TrackScroll(&r.scroll).Grow(1).MinHeight(0).FillWidth().Justify(ui.Start).Children(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				r.menus(c, "", false)
				r.fields(c)
				r.menus(c, "", true)
				actions(false)
			})
		})
		if len(buttons) > 0 && buttons[0].Group == 0 {
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
			actions(true)
		}
	})
}
func (r *Runtime) Catalog(c *ui.Context, frame connectionview.Snapshot) Report {
	return r.catalog(c, frame, 0, 0, false)
}

// CatalogContent mounts the existing catalog in the shared dialog.
func (r *Runtime) CatalogContent(c *ui.Context, frame connectionview.Snapshot, width, height float32) Report {
	return r.catalog(c, frame, width, height, true)
}

func (r *Runtime) catalog(c *ui.Context, frame connectionview.Snapshot, width, height float32, embedded bool) Report {
	r.frame = frame
	v := frame.Values()
	c = c.Key(v.Scene)
	open := v.Open
	if !r.mounted || r.scene != v.Scene || r.version != v.Reading.Version {
		stdwidgets.RestorePosition(&r.list, v.Reading.Position)
		r.scroll.X, r.scroll.Y = v.Reading.X, v.Reading.Y
		r.scene, r.version, r.mounted = v.Scene, v.Reading.Version, true
	}
	draw := func() {
		if !v.Available {
			ui.Text(c, v.Error).FillWidth()
			if !embedded && ui.Button(c, frame.Text("关闭")).Clicked() {
				r.emit(connectionview.CloseCatalog, "", "")
			}
			return
		}
		w, h := c.Size()
		column := ui.Column(c).Gap(8)
		if embedded {
			w, h = width, height
			column.FillWidth().MinWidth(0).Height(height)
		} else {
			column.Width(min(float32(940), max(float32(320), w-48))).Height(min(float32(620), max(float32(300), h-70)))
		}
		column.Children(func() {
			viewui.PanelHeading(c).Children(func() {
				viewui.PanelTitle(c, frame.Text("仓库管理"))
				label := frame.Text("登记仓库")
				if v.Section == "connections" || v.Section == "executions" {
					label = frame.Text("新增配置")
				}
				if r.iconButton(c.Key(v.PanelToken+":new"), "plus", label).Disabled(v.Busy).Clicked() {
					r.emit(connectionview.NewEntry, "", "")
				}
				if !embedded && r.iconButton(c, "close", frame.Text("关闭管理窗口")).Clicked() {
					r.emit(connectionview.CloseCatalog, "", "")
				}
			})
			if embedded {
				viewui.PanelDivider(c)
			}
			section := 0
			if v.Section == "connections" {
				section = 1
			} else if v.Section == "executions" {
				section = 2
			}
			connections, executions := frame.Text("连接配置"), frame.Text("执行配置")
			if w < 420 && c.Locale() == "en" {
				connections, executions = frame.Text("连接"), frame.Text("执行环境")
			}
			if ui.Tabs(c, &section, frame.Text("仓库"), connections, executions).Changed() {
				r.emit(connectionview.ChangeSection, "", []string{"repositories", "connections", "executions"}[section])
			}
			ui.Row(c).FillWidth().Gap(6).Children(func() {
				field := connectionview.Field{Name: "query", InputKey: "catalog/query", Lifetime: v.QueryLifetime, Value: v.Query, Caption: frame.Text("搜索仓库"), Placeholder: frame.Text("搜索名称、分组或位置")}
				if v.ProfileKind == "connection" {
					field.Placeholder = frame.Text("搜索名称、用户、主机或端口")
				} else if v.ProfileKind == "execution" {
					field.Placeholder = frame.Text("搜索名称、后端或程序路径")
				}
				// Query is a panel intention, distinct from the selected editor draft.
				style := v.Style
				edit := viewui.TextInput(c, field.InputKey, field.Lifetime, field.Value, viewui.TextDecoration{Decorated: style.InputDecorated, Border: style.InputBorder})
				r.report.Inputs = append(r.report.Inputs, Input{field.InputKey, edit.Element})
				edit.Element.Grow(1).MinWidth(60).Placeholder(field.Placeholder).Label(field.Caption)
				if edit.Element.Changed() {
					r.emit(connectionview.FilterQuery, "", edit.Value)
				}
				if v.Query != "" && r.iconButton(c, "close", frame.Text("清除仓库搜索")).Clicked() {
					r.emit(connectionview.FilterQuery, "", "")
					edit.Element.Focus()
				}
				if v.Section != "connections" && v.Section != "executions" {
					modes := []connectionview.Choice{{Value: "normal", Label: frame.Text("未归档")}, {Value: "favorites", Label: frame.Text("收藏")}, {Value: "archived", Label: frame.Text("已归档")}, {Value: "all", Label: frame.Text("全部")}}
					label := modes[0].Label
					for _, choice := range modes {
						if choice.Value == v.Mode {
							label = choice.Label
						}
					}
					r.menu(c, "mode", label, connectionview.FilterMode, "", modes, v.Mode).Width(105).Label(frame.Text("条目范围"))
					orders := []connectionview.Choice{{Value: "recent", Label: frame.Text("最近打开")}, {Value: "name", Label: frame.Text("名称")}, {Value: "custom", Label: frame.Text("自定义顺序")}}
					label = orders[0].Label
					for _, choice := range orders {
						if choice.Value == v.Order {
							label = choice.Label
						}
					}
					r.menu(c, "order", label, connectionview.FilterOrder, "", orders, v.Order).Width(125).Disabled(v.Busy).Label(frame.Text("仓库排序"))
				}
			})
			if v.InteractionError != "" {
				ui.Text(c, frame.Text("仓库管理操作失败：")+v.InteractionError).FillWidth().FontSize(11).TextColor(c.Theme().Danger)
			}
			if v.Error != "" {
				ui.Text(c, v.Error).FillWidth().TextColor(c.Theme().Danger)
			}
			if w < 720 {
				ui.Column(c).Grow(1).FillWidth().Gap(8).Children(func() {
					listHeight := min(float32(128), max(float32(80), (h-210)/4))
					if v.ProfileKind != "" && len(frame.Rows()) <= 1 {
						listHeight = 44
					}
					ui.Column(c).Height(listHeight).FillWidth().Children(func() { r.catalogList(c) })
					ui.Box(c).Height(1).FillWidth().Background(c.Theme().Border)
					ui.Column(c).Grow(1).FillWidth().Justify(ui.Start).Children(func() { r.catalogEditor(c) })
				})
			} else {
				ui.Row(c).Grow(1).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
					ui.Column(c).FillHeight().Justify(ui.Start).Grow(1).MinWidth(160).Children(func() { r.catalogList(c) })
					ui.Box(c).Width(1).FillHeight().Background(c.Theme().Border)
					ui.Column(c).FillHeight().Justify(ui.Start).Width(360).MinWidth(220).Shrink(1).Children(func() { r.catalogEditor(c) })
				})
			}
			r.job(c, v.Job)
			if v.CheckVersion != "" {
				ui.Text(c, v.CheckVersion).FontSize(11).TextColor(c.Theme().TextMuted)
			}
		})
	}
	if embedded {
		draw()
	} else {
		ui.Modal(c, &open, draw)
	}
	if v.Open && !open {
		r.emit(connectionview.CloseCatalog, "", "")
		r.report.Actions[len(r.report.Actions)-1].Source = "internal"
	}
	r.report.HasReading = true
	r.report.Reading = connectionview.Reading{Position: stdwidgets.SnapshotPosition(&r.list), X: r.scroll.X, Y: r.scroll.Y, Version: r.version}
	return r.drain()
}
func (r *Runtime) CatalogReading() (string, connectionview.Reading, bool) {
	if r == nil || !r.mounted {
		return "", connectionview.Reading{}, false
	}
	return r.scene, connectionview.Reading{Position: stdwidgets.SnapshotPosition(&r.list), X: r.scroll.X, Y: r.scroll.Y, Version: r.version}, true
}
