package connectionui

import (
	"github.com/egoist/mygo/ui"
	"xggit/internal/connectionview"
	"xggit/internal/viewui"
)

func (r *Runtime) Browser(c *ui.Context, frame connectionview.Snapshot) Report {
	r.frame = frame
	v := frame.Values()
	c = c.Key(v.Scene)
	open := v.Open
	width, height := c.Size()
	fields := frame.Fields()
	showType := width >= 640
	heading, confirm := frame.Text("打开仓库"), frame.Text("打开")
	if v.BrowserPicking {
		heading, confirm = frame.Text("选择仓库目录"), frame.Text("选择")
	}
	ui.Modal(c, &open, func() {
		ui.Column(c).Width(660).MaxWidth(max(float32(290), width-44)).Height(min(float32(530), max(float32(290), height-44))).Gap(9).Children(func() {
			ui.Text(c, heading).FontSize(20).Bold()
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, frame.Text("位置"))
				r.field(c, fields[0])
			})
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				var submitted bool
				group := viewui.SearchFieldGroup(c.Key("path-group"), viewui.TextDecoration{Decorated: v.Style.InputDecorated, Border: v.Style.InputBorder})
				group.Children(func() {
					address := r.input(c.Key("address"), fields[1]).Tooltip(fields[1].Value).MinWidth(0).Grow(1).Border(0, c.Theme().Border).Radius(0)
					submitted = address.Submitted()
					r.browserMenu(c, "clock", fields[3])
				})
				goButton := r.iconButton(c.Key("go"), "forward", frame.Text("前往"))
				if submitted || goButton.Clicked() {
					r.emit(connectionview.BrowseFolder, "go", "")
				}
				if r.iconButton(c.Key("refresh"), "refresh", frame.Text("刷新")).Clicked() {
					r.emit(connectionview.BrowseFolder, "refresh", "")
				}
			})
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				r.input(c.Key("filter"), fields[2]).MinWidth(0).Grow(1)
				r.browserHiddenToggle(c.Key("hidden"), v.BrowserShowHidden)
				r.browserMenu(c, "sort", fields[4])
			})
			if v.Busy {
				ui.Text(c, frame.Text("正在读取目录…")).FontSize(12).TextColor(c.Theme().TextMuted)
			} else if v.Error != "" {
				ui.Text(c, v.Error).SingleLine().Ellipsis("…").FillWidth().Tooltip(v.Error).TextColor(c.Theme().Danger)
			}
			r.browserList(c.Key(v.RowsToken), showType)
			ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
				if !v.OpenDisabled {
					target := v.Selected
					if target == "" {
						target = frame.Text("当前目录") + " · " + fields[1].Value
					}
					if width > 515 && v.Selected != "" {
						ui.Text(c, frame.Text("↵ 进入目录")).FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
					}
					ui.Row(c).Grow(1).MinWidth(0).Children(func() { viewui.MiddleText(c, target, 11).TextColor(c.Theme().TextMuted) })
				}
				if ui.Button(c.Key("cancel"), frame.Text("取消")).Shrink(0).Clicked() {
					r.emit(connectionview.BrowseFolder, "close", "")
				}
				if r.primary(c.Key(v.DraftToken+":browse-open"), confirm).Disabled(v.OpenDisabled).Clicked() {
					r.emit(connectionview.OpenBrowsedRepository, "", "")
				}
			})
		})
	})
	if v.Open && !open {
		r.emit(connectionview.BrowseFolder, "close", "")
		r.report.Actions[len(r.report.Actions)-1].Source = "internal"
	}
	return r.drain()
}

func (r *Runtime) browserHiddenToggle(c *ui.Context, visible bool) {
	label, name := r.frame.Text("显示隐藏文件夹"), "eye-off"
	if visible {
		label, name = r.frame.Text("隐藏文件夹"), "eye"
	}
	if r.iconButton(c, name, label).Center().Clicked() {
		if visible {
			r.emit(connectionview.EditField, "hidden", "false")
		} else {
			r.emit(connectionview.EditField, "hidden", "true")
		}
	}
}

func (r *Runtime) browserMenu(c *ui.Context, icon string, field connectionview.Field) {
	v := r.frame.Values()
	r.iconButton(c.Key(v.DraftToken+":"+field.Name), icon, field.Caption).Disabled(len(field.Choices) == 0).Menu(func(m *ui.Menu) {
		for _, choice := range field.Choices {
			if m.Item(choice.Label).Checked(choice.Value == field.Value).Disabled(choice.Disabled).Chosen() {
				r.report.Actions = append(r.report.Actions, Action{connectionview.BrowseFolder, v.Scene, v.PanelToken, v.DraftToken, field.Name, choice.Value, "menu"})
			}
		}
	})
}

func (r *Runtime) browserColumns(c *ui.Context, row connectionview.Row, showType bool) {
	ui.Row(c).FillWidth().Padding(4, 8).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Row(c).MinWidth(0).Grow(1).Gap(7).AlignItems(ui.Center).Children(func() {
			name := "folder"
			if row.ID == ".." {
				name = "up"
			}
			icon := r.frame.Icon(name)
			ui.Icon(c, icon.Image).Size(15, 15).Shrink(0).TextColor(icon.Color)
			if !showType && row.Kind != "" && row.Kind != r.frame.Text("文件夹") {
				ui.Text(c, "↗").Tooltip(row.Kind).Shrink(0)
			}
			viewui.MiddleText(c, row.Name, 12).Label(row.Name).PassThrough()
		})
		if showType {
			ui.Text(c, row.Kind).SingleLine().Ellipsis("…").Width(86).Shrink(0).FontSize(11).TextColor(c.Theme().TextMuted).Tooltip(row.Kind)
		}
		ui.Text(c, row.Modified).SingleLine().Width(116).Shrink(0).FontSize(11).TextColor(c.Theme().TextMuted)
	})
}

func (r *Runtime) browserList(c *ui.Context, showType bool) {
	v, rows := r.frame.Values(), r.frame.Rows()
	if len(rows) == 0 {
		ui.Column(c).Fill().Center().Children(func() {
			if !v.Busy && v.Error == "" {
				ui.Text(c, r.frame.Text("没有匹配的文件夹")).TextColor(c.Theme().TextMuted)
			}
		})
		return
	}
	selected := -1
	for i, row := range rows {
		if row.ID == v.Selected {
			selected = i
			break
		}
	}
	r.list.Selected = &selected
	r.list.Key = func(i int) any { return v.RowsToken + ":" + rows[i].ID }
	list := ui.List(c, &r.list, len(rows), func(i int) {
		r.browserColumns(c, rows[i], showType)
	}).Fill().Label(r.frame.Text("文件夹")).Disabled(v.Busy)
	if list.Submitted() && selected >= 0 && selected < len(rows) {
		r.emit(connectionview.BrowseFolder, "enter", rows[selected].ID)
	} else if list.Changed() && selected >= 0 && selected < len(rows) {
		r.emit(connectionview.BrowseFolder, "select", rows[selected].ID)
	}
}
