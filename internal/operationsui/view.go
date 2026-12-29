// Package operationsui owns native operation-history widgets. Business filter,
// expansion, records, receipts and undo/redo execution remain in Core.
package operationsui

import (
	"time"
	"xggit/internal/operationsview"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewui"

	"github.com/egoist/mygo/ui"
)

type Action struct {
	Kind                                                     operationsview.ActionKind
	Scene, Token, Name, Value, Target, Task, Inverse, Source string
	Enabled                                                  bool
}
type Input struct {
	Key     string
	Element ui.Element
}
type Report struct {
	Actions []Action
	Inputs  []Input
	Reading operationsview.Reading
}
type Runtime struct {
	focus        viewui.FocusGroup
	frame        operationsview.Snapshot
	report       Report
	list         ui.ListState
	scene        string
	version      uint64
	mounted      bool
	confirmToken string
}

func New() *Runtime { return &Runtime{} }
func (r *Runtime) emit(kind operationsview.ActionKind, name, value, target, task, inverse string, on bool) {
	v := r.frame.Values()
	r.report.Actions = append(r.report.Actions, Action{Kind: kind, Source: "button", Scene: v.Scene, Token: v.Token, Name: name, Value: value, Target: target, Task: task, Inverse: inverse, Enabled: on})
}
func (r *Runtime) iconButton(c *ui.Context, name, label, owner string) ui.Element {
	v := r.frame.Values()
	b := ui.ButtonBase(c.Key(v.Token+":"+name+":"+label)).Role(ui.RoleButton).Label(label).Tooltip(label).Size(26, 24).Shrink(0).Radius(3)
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	b = r.focus.Bind(c, b, "icon:"+owner+":"+name, true)
	return b.Children(func() { icon := r.frame.Icon(name); ui.Icon(c, icon.Image).Size(14, 14).TextColor(icon.Color) })
}
func (r *Runtime) resultMenu(c *ui.Context) {
	v := r.frame.Values()
	frame := r.frame
	b := ui.MenuButton(c.Key(v.Token+":result"), v.ResultLabel, func(m *ui.Menu) {
		for _, choice := range []struct{ ID, Label string }{{"all", "全部结果"}, {"abnormal", "仅异常"}, {"running", "正在运行"}, {"canceled", "已取消"}} {
			if m.Item(frame.Text(choice.Label)).Checked(v.Result == choice.ID).Chosen() {
				r.report.Actions = append(r.report.Actions, Action{Kind: operationsview.Filter, Source: "menu", Scene: v.Scene, Token: v.Token, Name: "result", Value: choice.ID})
			}
		}
	}).Height(24).Padding(2, 7).Gap(4).AlignItems(ui.Center).Width(110).Label(frame.Text("操作结果"))
	if v.MenuDecorated {
		b.Border(1, v.MenuBorder)
	}
}
func (r *Runtime) details(c *ui.Context, row operationsview.Row) {
	v := r.frame.Values()
	key := v.Token + ":" + row.ID
	ui.Row(c).FillWidth().MinWidth(0).Gap(8).Children(func() {
		ui.Text(c, row.DetailTarget).FillWidth().MinWidth(0).Grow(1).FontSize(12)
		if row.HasTasks && ui.Button(c.Key(key+":diagnostics"), r.frame.Text("相关诊断")).Clicked() {
			r.emit(operationsview.Diagnostics, "", "", row.ID, "", "", false)
		}
		if r.iconButton(c, "copy", r.frame.Text("复制操作记录"), row.ID).Clicked() {
			r.emit(operationsview.Copy, "", "", row.ID, "", "", false)
		}
	})
	ui.Row(c).FillWidth().MinWidth(0).Gap(8).Children(func() {
		ui.Column(c).MinWidth(0).MaxWidth(230).Grow(1).Gap(4).Children(func() {
			ui.Text(c, r.frame.Text("操作前")).Bold().FontSize(11)
			ui.Text(c, row.Before).FillWidth().FontSize(11)
		})
		ui.Column(c).MinWidth(0).Grow(1).Gap(4).Children(func() { ui.Text(c, row.AfterLabel).Bold().FontSize(11); ui.Text(c, row.After).FillWidth().FontSize(11) })
	})
	if row.HasCommand {
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, row.Command).Font("monospace").FontSize(11).MinWidth(0).Grow(1).SingleLine().Ellipsis("…")
			if ui.Button(c.Key(key+":inspect"), r.frame.Text("查看命令与状态")).Clicked() {
				r.emit(operationsview.Inspect, "", "", row.ID, "", "", false)
			}
		})
		if row.Arguments != "" {
			ui.Text(c, row.Arguments).Font("monospace").FontSize(11).FillWidth().MaxHeight(70).Clip()
		}
	}
	if row.HasReceipts {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if ui.Button(c.Key(key+":receipts"), row.ReceiptsLabel).Clicked() {
				r.emit(operationsview.Receipts, "", "", row.ID, "", "", false)
			}
			if row.Omitted != "" {
				ui.Text(c, row.Omitted).FontSize(11).TextColor(c.Theme().Warning)
			}
			if row.Untracked {
				ui.Text(c, r.frame.Text("部分执行未逐项采集")).FontSize(11).TextColor(c.Theme().Warning)
			}
		})
	} else {
		ui.Text(c, r.frame.Text("无收据数据")).FontSize(11).TextColor(c.Theme().TextMuted)
	}
	if row.TaskOverflow {
		ui.Text(c, r.frame.Text("部分读取任务未逐项保留")).FontSize(11).TextColor(c.Theme().Warning)
	}
	if row.StateOmitted {
		ui.Text(c, r.frame.Text("状态参数超出保留上限，快照不完整")).FontSize(11).TextColor(c.Theme().Warning)
	}
	for _, task := range row.Tasks {
		ui.Row(c.Key(task.Key)).FillWidth().Gap(8).Padding(2, 16).Children(func() {
			if ui.Button(c.Key(key+":"+task.Key), task.Label).MinWidth(0).Clicked() {
				r.emit(operationsview.Diagnostics, "", "", row.ID, task.Key, "", false)
			}
		})
	}
}
func (r *Runtime) listView(c *ui.Context) {
	v := r.frame.Values()
	rows := r.frame.Rows()
	w, _ := c.Size()
	compact := w < 800
	r.list.Key = func(i int) any { return v.Scene + ":" + rows[i].ID }
	ui.List(c, &r.list, len(rows), func(i int) {
		row := rows[i]
		ui.Column(c.Key(row.ID)).FillWidth().MinWidth(0).Padding(3, 6).Gap(6).Children(func() {
			button := ui.ButtonBase(c.Key(v.Token+":"+row.ID+":expand")).Role(ui.RoleButton).Label(row.Label).FillWidth().MinWidth(0).Padding(5, 4)
			button = r.focus.Bind(c, button, "row:"+row.ID, true)
			if button.Clicked() {
				r.emit(operationsview.Select, "", "", row.ID, "", "", !row.Expanded)
			}
			if row.Expanded || !v.NoRowHover && button.Hovered() {
				button.Background(c.Theme().SurfaceHover)
			}
			button.Column().Children(func() {
				ui.Row(c).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
					arrow := "▸"
					if row.Expanded {
						arrow = "▾"
					}
					ui.Text(c, arrow).Width(12)
					if !compact {
						ui.Text(c, row.Started).Font("monospace").FontSize(11).Width(104)
					}
					viewui.MatchedText(c, row.Kind, v.Query, 12, false).Width(118)
					viewui.MatchedText(c, row.Target, v.Query, 12, true).Grow(1)
					if !compact {
						viewui.MatchedText(c, row.Repository, v.Query, 11, true).Width(95)
						ui.Text(c, row.Duration).Width(76).TextAlign(ui.End).Font("monospace").FontSize(11)
					}
					ui.Text(c, row.Status).FontSize(11).TextColor(row.Color).Width(72)
				})
				if compact {
					ui.Row(c).FillWidth().Padding(2, 20, 0, 20).Gap(12).Children(func() {
						viewui.MatchedText(c, row.Repository, v.Query, 11, true).Grow(1)
						ui.Text(c, row.Started+"    "+row.Duration).FontSize(10).TextColor(c.Theme().TextMuted)
					})
				}

			})
			if row.Expanded {
				r.details(c, row)
			}
		})
	}).Grow(1).MinHeight(0).FillWidth().Label(r.frame.Text("用户操作列表"))
}
func (r *Runtime) Render(c *ui.Context, frame operationsview.Snapshot) Report {
	r.frame = frame
	v := frame.Values()
	r.focus.Begin(c, v.Scene)
	defer r.focus.End()
	if !r.mounted || r.scene != v.Scene || r.version != v.Reading.Version {
		stdwidgets.RestorePosition(&r.list, v.Reading.Position)
		r.scene, r.version, r.mounted = v.Scene, v.Reading.Version, true
	}
	c = c.Key(v.Scene)
	if v.Running {
		c.After(time.Second)
	}
	open := v.Open
	ui.Modal(c, &open, func() {
		w, h := c.Size()
		ui.Column(c).Width(min(float32(1050), max(float32(240), w-40))).Height(min(float32(690), max(float32(220), h-40))).Gap(8).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, frame.Text("操作历史")).FontSize(15).Bold().Shrink(0)
				edit := viewui.TextInput(c, operationsview.FilterKey, v.QueryLifetime, v.Query, viewui.TextDecoration{Decorated: v.InputDecorated, Border: v.InputBorder})
				input := edit.Element.MinWidth(0).Grow(1).Placeholder(frame.Text("搜索操作、仓库或目标…")).Label(frame.Text("搜索操作历史"))
				r.report.Inputs = append(r.report.Inputs, Input{operationsview.FilterKey, input})
				if input.Changed() {
					r.emit(operationsview.Filter, "query", edit.Value, "", "", "", false)
				}
				if v.Query != "" && r.iconButton(c, "close", frame.Text("清除操作搜索"), "").Clicked() {
					r.emit(operationsview.Filter, "query", "", "", "", "", false)
				}
				repoOnly := v.RepoOnly
				if ui.Checkbox(c.Key(v.Token+":scope"), &repoOnly, frame.Text("当前仓库")).Changed() {
					scope := "all"
					if repoOnly {
						scope = "repository"
					}
					r.emit(operationsview.Filter, "scope", scope, "", "", "", false)
				}
				if r.iconButton(c, "close", frame.Text("关闭操作历史"), "panel").Clicked() {
					r.emit(operationsview.Close, "", "", "", "", "", false)
				}
			})
			ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
				if v.Owner != "" {
					ui.Text(c, viewui.MiddleFit(c, v.Owner, 130, 11)).Tooltip(v.Owner).FontSize(11).TextColor(c.Theme().TextMuted)
				}
				for _, item := range []struct {
					Kind  operationsview.ActionKind
					Value operationsview.Inverse
				}{{operationsview.Undo, v.Undo}, {operationsview.Redo, v.Redo}} {
					if ui.Button(c.Key(item.Value.Identity+":"+item.Value.Token), viewui.MiddleFit(c, item.Value.Label, min(float32(255), w*.34), 12)).Label(item.Value.Label).Tooltip(item.Value.Label).Disabled(!item.Value.Enabled).Clicked() {
						r.emit(item.Kind, "", "", "", "", item.Value.Token, false)
					}
				}
				ui.Spacer(c).Grow(1)
				if v.Filtered {
					if ui.Button(c.Key(v.Token+":reset"), frame.Text("清除操作筛选")).Clicked() {
						r.emit(operationsview.ResetFilters, "", "", "", "", "", false)
					}
				} else if v.ClearLabel != "" {

					ui.MenuButton(c.Key("clear"), v.ClearLabel, func(menu *ui.Menu) {
						menu.Item(frame.Text("仅删除记录，保留收藏和撤销历史")).Disabled(true)
						if !menu.Item(v.ConfirmLabel).Chosen() {
							r.confirmToken = v.Token
							return
						}
						if r.confirmToken == v.Token {
							r.report.Actions = append(r.report.Actions, Action{Kind: operationsview.Clear, Scene: v.Scene, Token: v.Token, Source: "menu"})
							r.confirmToken = ""
						}
					}).Label(frame.Text("清空操作记录")).Height(24).Padding(2, 6)
				}
				r.resultMenu(c)
			})
			if v.Notice != "" {
				ui.Text(c, v.Notice).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").FillWidth().Tooltip(v.Notice)
			}
			if !v.Recording {
				ui.Text(c, frame.Text("操作记录已关闭，已有历史保留")).FontSize(11).FillWidth()
			}
			if v.SaveFailure {
				ui.Text(c, frame.Text("操作历史暂无法保存，当前记录仅保留在内存")).FontSize(11).TextColor(c.Theme().Danger).FillWidth()
			}
			if len(frame.Rows()) == 0 {
				ui.Text(c, frame.Text("暂无匹配的操作记录")).Padding(12).TextColor(c.Theme().TextMuted)
			}
			r.listView(c)
			ui.Text(c, v.Count).FontSize(11).TextColor(c.Theme().TextMuted)
		})
	})
	if v.Open && !open {
		r.report.Actions = append(r.report.Actions, Action{Kind: operationsview.Close, Scene: v.Scene, Token: v.Token, Source: "internal"})
	}
	r.report.Reading = operationsview.Reading{Position: stdwidgets.SnapshotPosition(&r.list), Version: r.version}
	report := r.report
	r.report = Report{}
	return report
}
func (r *Runtime) Reading() (string, operationsview.Reading, bool) {
	if r == nil || !r.mounted {
		return "", operationsview.Reading{}, false
	}
	return r.scene, operationsview.Reading{Position: stdwidgets.SnapshotPosition(&r.list), Version: r.version}, true
}
