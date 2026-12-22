// Package logui owns log-console widgets and native reading components. Its
// finite reports carry semantic intent and component reading, never a Store,
// diagnostic record pointer, execution callback or writable application object.
package logui

import "xggit/internal/stdreader"

import "xggit/internal/stdwidgets"

import (
	"fmt"
	"github.com/egoist/mygo/ui"

	"xggit/internal/logview"
	"xggit/internal/viewui"
)

type ReaderIntent struct {
	Mode, Query, Line, Direction, Option string
	HasQuery, HasLine, Enabled           bool
}
type Action struct {
	ReaderVersion                                               uint64
	Kind                                                        logview.ActionKind
	Scene, Token, DetailScene, ReaderToken, Name, Value, Source string
	Enabled                                                     bool
	Reader                                                      ReaderIntent
}
type Input struct {
	Key     string
	Element ui.Element
}
type Reading struct {
	Position stdwidgets.ListPosition
	Anchor   string
	Version  uint64
}
type BodyReading struct {
	Identity string
	Version  uint64
	Reading  stdreader.ReadingState
	Focused  bool
}
type Report struct {
	Actions       []Action
	Inputs        []Input
	HasReading    bool
	Reading       Reading
	Body          BodyReading
	HasBody       bool
	FocusConsumed uint64
}
type Runtime struct {
	frame                       logview.Snapshot
	report                      Report
	list                        ui.ListState
	scene                       string
	mounted                     bool
	restoreVersion, followEpoch uint64
	restoreAnchor               string
	restorePosition             stdwidgets.ListPosition
	restorePending              bool
	detailScene                 string
	editors                     map[string]*stdreader.State
	readerVersion               map[string]uint64
	bodyFocus                   map[string]uint64
	consoleRows                 []logview.Row
}

func New() *Runtime { return &Runtime{} }
func (r *Runtime) emit(kind logview.ActionKind, name, value, source string, enabled bool) {
	v, d := r.frame.Values(), r.frame.Detail()
	r.report.Actions = append(r.report.Actions, Action{Kind: kind, Scene: v.Scene, Token: v.Token, DetailScene: d.Scene, ReaderToken: d.ReaderToken, Name: name, Value: value, Source: source, Enabled: enabled})
}
func (r *Runtime) drain() Report { value := r.report; r.report = Report{}; return value }
func (r *Runtime) icon(c *ui.Context, name string) ui.Element {
	v := r.frame.Icon(name)
	return ui.Icon(c, v.Image).Size(14, 14).Shrink(0).TextColor(v.Color)
}
func (r *Runtime) button(c *ui.Context, name, label string) ui.Element {
	v, d := r.frame.Values(), r.frame.Detail()
	b := ui.ButtonBase(c.Key(v.Token+":"+d.ReaderToken+":"+name)).Role(ui.RoleButton).Label(label).Tooltip(label).Size(26, 24).Shrink(0).Radius(3)
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	return b.Children(func() { r.icon(c, name) })
}
func (r *Runtime) menu(c *ui.Context, key, label string, kind logview.ActionKind, name string, choices []logview.Choice, selected string) ui.Element {
	v, d := r.frame.Values(), r.frame.Detail()
	b := ui.MenuButton(c.Key(v.Token+":"+d.Token+":"+key), label, func(m *ui.Menu) {
		for _, choice := range choices {
			if m.Item(choice.Label).Checked(choice.Value == selected).Disabled(choice.Disabled).Chosen() {
				r.report.Actions = append(r.report.Actions, Action{Kind: kind, Scene: v.Scene, Token: v.Token, DetailScene: d.Scene, ReaderToken: d.ReaderToken, Name: name, Value: choice.Value, Source: "menu"})
			}
		}
	}).Label(label).Height(24).Padding(2, 7).Gap(4).AlignItems(ui.Center).Justify(ui.SpaceBetween)
	if v.Style.MenuDecorated {
		b.Border(1, v.Style.MenuBorder)
	}
	return b
}
func (r *Runtime) filter(c *ui.Context, name string) {
	for _, field := range r.frame.Filters() {
		if field.Name == name {
			b := r.menu(c, field.Name, field.Label, logview.Filter, field.Name, field.Choices, field.Value).Label(field.Accessible)
			if field.Width > 0 {
				b.Width(field.Width)
			}
			if field.Grow {
				b.Grow(1).MinWidth(0)
			}
			return
		}
	}
}
func (r *Runtime) level(c *ui.Context, level string, color ui.Color) {
	ui.Text(c, level).Width(52).TextAlign(ui.Center).Font("monospace").FontSize(10).Bold().Padding(2, 3).Radius(3).TextColor(color).Background(ui.RGBA(color.R, color.G, color.B, .12))
}
func activeFilter(f logview.FilterField) bool {
	return f.Name != "source" && len(f.Choices) > 0 && f.Value != f.Choices[0].Value
}

func (r *Runtime) filterMenu(c *ui.Context) {
	v := r.frame.Values()
	fields := r.frame.Filters()
	n := 0
	for _, f := range fields {
		if activeFilter(f) {
			n++
		}
	}
	label := r.frame.Text("筛选")
	if n > 0 {
		label = fmt.Sprintf(r.frame.Text("筛选 · %d"), n)
	}
	b := ui.MenuButton(c.Key(v.Token+":filters"), label, func(menu *ui.Menu) {
		for _, f := range fields {
			if f.Name == "source" {
				continue
			}
			menu.Submenu(f.Accessible+" · "+f.Label, func(child *ui.Menu) {
				for _, item := range f.Choices {
					if child.Item(item.Label).Checked(f.Value == item.Value).Chosen() {
						r.report.Actions = append(r.report.Actions, Action{Kind: logview.Filter, Scene: v.Scene, Token: v.Token, Source: "menu", Name: f.Name, Value: item.Value})
					}
				}
			})
		}
		menu.Separator()
		if menu.Item(r.frame.Text("清除全部日志条件")).Disabled(!v.Filtered).Chosen() {
			r.emit(logview.ClearFilters, "", "", "menu", false)
		}
	}).Height(24).MinWidth(64).Shrink(0).Padding(2, 7).Justify(ui.SpaceBetween).Label(r.frame.Text("筛选"))
	if v.Style.MenuDecorated {
		b.Border(1, v.Style.MenuBorder)
	}
}

func filterName(field string) string {
	switch field {
	case "repository":
		return "仓库"
	case "kind":
		return "类型"
	case "operation":
		return "任务"
	case "result":
		return "结果"
	}
	return "级别"
}

type filterChip struct {
	name, label, tooltip string
	width                float32
}

// The search field keeps this much room for typing beside the conditions.
const queryMinWidth = 120

// searchField holds the chosen conditions and the query in one fixed-height frame.
func (r *Runtime) searchField(c *ui.Context) {
	v := r.frame.Values()
	var chips []filterChip
	add := func(name, label, tooltip string) {
		w, _ := c.MeasureText(0, ui.Span{Text: label, Size: 11})
		chips = append(chips, filterChip{name, label, tooltip, min(float32(180), w+30)})
	}
	for _, f := range r.frame.Filters() {
		if activeFilter(f) {
			add(f.Name, r.frame.Text(filterName(f.Name))+" "+f.Label, f.Accessible+" · "+f.Label)
		}
	}
	if v.Association != "" {
		add("association", v.Association, v.Association)
	}
	field := ui.Row(c.Key("log-search")).Height(26).MinWidth(0).Grow(1).Padding(0, 3).Gap(4).AlignItems(ui.Center).
		Radius(c.Theme().Radius).Background(c.Theme().Surface).Border(1, c.Theme().Border)
	if v.Style.InputDecorated {
		field.Border(1, v.Style.InputBorder)
	}
	total := float32(0)
	for _, chip := range chips {
		total += chip.width + 4
	}
	merged := len(chips) > 0 && field.Bounds().W > 0 && total > field.Bounds().W-queryMinWidth
	remove := func(name string) {
		if name == "association" {
			r.emit(logview.ClearAssociation, "", "", "button", false)
			return
		}
		for _, f := range r.frame.Filters() {
			if f.Name == name {
				r.emit(logview.Filter, name, f.Choices[0].Value, "button", false)
			}
		}
	}
	field.Children(func() {
		if merged {
			ui.MenuButton(c.Key(v.Token+":merged"), fmt.Sprintf(r.frame.Text("%d 项条件"), len(chips)), func(menu *ui.Menu) {
				for _, chip := range chips {
					if menu.Item(r.frame.Text("移除筛选条件：") + chip.tooltip).Chosen() {
						remove(chip.name)
					}
				}
			}).Height(20).Padding(0, 6).Shrink(0)
		} else {
			for _, chip := range chips {
				ui.Row(c.Key("chip/"+chip.name)).Height(20).Width(chip.width).Shrink(0).Padding(0, 2, 0, 6).Gap(2).AlignItems(ui.Center).
					Radius(3).Background(c.Theme().SurfaceHover).Tooltip(chip.tooltip).Children(func() {
					ui.Text(c, chip.label).FontSize(11).SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Shrink(1)
					label := r.frame.Text("移除筛选条件：") + chip.tooltip
					if r.button(c.Key(chip.name), "close", label).Size(18, 18).Clicked() {
						remove(chip.name)
					}
				})
			}
		}
		edit := viewui.TextInput(c, "diagnostic/query", v.QueryLifetime, v.Query, viewui.TextDecoration{})
		input := edit.Element.Height(22).Padding(0, 6).Border(0, c.Theme().Border).MinWidth(0).Grow(1).Placeholder(r.frame.Text("搜索任务、仓库或结果…")).Label(r.frame.Text("搜索诊断日志"))
		if input.FocusVisible() {
			field.Border(1, c.Theme().Focus)
		}
		r.report.Inputs = append(r.report.Inputs, Input{"diagnostic/query", input})
		if input.Changed() {
			r.emit(logview.Filter, "query", edit.Value, "button", false)
		}
		if v.Query != "" && r.button(c, "close", r.frame.Text("清除日志搜索")).Size(22, 22).Clicked() {
			r.emit(logview.Filter, "query", "", "button", false)
		}
	})
}
func (r *Runtime) listView(c *ui.Context, compact bool) {
	v := r.frame.Values()
	rows := r.frame.Rows()
	if r.restorePending && !v.ReadBusy {
		if r.restoreAnchor != "" {
			for i, row := range rows {
				if row.Key == r.restoreAnchor {
					position := r.restorePosition
					position.Row = i
					stdwidgets.RestorePosition(&r.list, position)
					break
				}
			}
		}
		r.restoreAnchor = ""
		r.restorePending = false
	}
	r.list.Key = func(i int) any {
		return v.Scene + ":" + rows[i].Key
	}
	ui.Row(c).FillWidth().Gap(8).Padding(3, 6).Children(func() {
		if compact {
			ui.Text(c, r.frame.Text("任务 / Git 调用")).FontSize(11).SingleLine().Grow(1)
			ui.Text(c, r.frame.Text("结果")).Width(92).FontSize(11)
			return
		}
		for _, column := range []struct {
			Label             string
			Width             float32
			End, Center, Grow bool
		}{{"时间", 92, false, false, false}, {"级别", 52, false, true, false}, {"ID", 46, true, false, false}, {"任务 / Git 调用", 0, false, false, true}, {"仓库", 100, false, false, false}, {"耗时", 84, true, false, false}, {"结果", 92, false, false, false}} {
			text := ui.Text(c, r.frame.Text(column.Label)).FontSize(11)
			if column.Width > 0 {
				text.Width(column.Width)
			}
			if column.Grow {
				text.MinWidth(0).Grow(1)
			}
			if column.End {
				text.TextAlign(ui.End)
			}
			if column.Center {
				text.TextAlign(ui.Center)
			}
		}
	})
	ui.Spacer(c).FillWidth().Height(1).Grow(0).Shrink(0).Background(c.Theme().Border).Label(r.frame.Text("日志表头分隔线"))
	ui.List(c, &r.list, len(rows), func(i int) {
		row := rows[i]
		b := ui.ButtonBase(c.Key(v.Scene+":"+row.Key)).Role(ui.RoleButton).Label(row.Label).FillWidth().MinWidth(0).Padding(4, 6)
		if !v.NoRowHover && b.Hovered() {
			b.Background(c.Theme().SurfaceHover)
		}
		b.Children(func() {
			if compact {
				ui.Column(c).FillWidth().MinWidth(0).Gap(3).Children(func() {
					ui.Row(c).FillWidth().MinWidth(0).AlignItems(ui.Center).Gap(8).Children(func() {
						r.level(c, row.Level, row.Color)
						ui.Text(c, row.ID).FontSize(11).TextColor(c.Theme().TextMuted)
						ui.Text(c, row.Title).Tooltip(row.Title).SingleLine().Ellipsis("…").Grow(1).MinWidth(0).FontSize(12)
						ui.Text(c, row.Status).Width(92).Tooltip(row.StatusTip).TextColor(row.Color).FontSize(11)
					})
					ui.Row(c).FillWidth().MinWidth(0).Gap(8).Children(func() {
						ui.Text(c, row.Time).FontSize(10).TextColor(c.Theme().TextMuted)
						ui.Text(c, row.Repository).Tooltip(row.Repository).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").FontSize(10).TextColor(c.Theme().TextMuted)
						ui.Text(c, row.Duration).Width(92).FontSize(10).TextColor(c.Theme().TextMuted)
					})
				})
				return
			}
			ui.Row(c).FillWidth().MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, row.Time).Width(92).Font("monospace").FontSize(11)
				r.level(c, row.Level, row.Color)
				ui.Text(c, row.ID).Width(46).TextAlign(ui.End).Font("monospace").FontSize(11).TextColor(c.Theme().TextMuted)
				ui.Text(c, row.Title).SingleLine().Ellipsis("…").MinWidth(0).Grow(1).FontSize(12)
				ui.Text(c, row.Repository).Width(100).SingleLine().Ellipsis("…").FontSize(11)
				ui.Text(c, row.Duration).Width(84).TextAlign(ui.End).Font("monospace").FontSize(11).TextColor(row.Color)
				ui.Text(c, row.Status).Tooltip(row.StatusTip).Width(92).FontSize(11).TextColor(row.Color)
			})
		})
		if b.Clicked() {
			kind := logview.SelectRecord
			if row.Task {
				kind = logview.SelectTask
			}
			r.emit(kind, "", row.Key, "button", false)
		}
	}).Grow(1).MinHeight(0).FillWidth().Label(r.frame.Text("Git 读取日志"))
}
func (r *Runtime) Console(c *ui.Context, frame logview.Snapshot) Report {
	r.frame = frame
	r.consoleRows = frame.Rows()
	first := !r.mounted || r.scene != frame.Values().Scene
	v := frame.Values()
	c = c.Key(v.Scene)
	if !r.mounted || r.scene != v.Scene || r.restoreVersion != v.ConsoleVersion {
		stdwidgets.RestorePosition(&r.list, v.ListPosition)
		r.list.FollowEnd = v.Follow
		if v.Follow && v.FollowEpoch != r.followEpoch {
			r.list.ScrollToEnd()
		}
		r.restoreAnchor = v.ListAnchor
		r.restorePosition = v.ListPosition
		r.restorePending = v.RestorePending
		r.scene, r.restoreVersion, r.followEpoch, r.mounted = v.Scene, v.ConsoleVersion, v.FollowEpoch, true
	} else if r.followEpoch != v.FollowEpoch {
		r.list.FollowEnd = v.Follow
		if v.Follow {
			r.list.ScrollToEnd()
		}
		r.followEpoch = v.FollowEpoch
	}
	open := v.Open
	d := frame.Detail()
	ui.Modal(c, &open, func() {
		c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyK, func() {
			r.report.Actions = append(r.report.Actions, Action{Kind: logview.OpenCommands, Scene: v.Scene, Token: v.Token, DetailScene: d.Scene, ReaderToken: d.ReaderToken, Source: "shortcut"})
		})
		w, h := c.Size()
		ui.Column(c).Width(min(float32(1080), max(float32(240), w-80))).Height(min(float32(650), max(float32(200), h-80))).Gap(8).Children(func() {
			ui.Row(c).FillWidth().MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, frame.Text("诊断控制台")).FontSize(15).Bold().MinWidth(0).Shrink(1).Grow(1)
				if r.button(c, "code", frame.Text("命令与状态")).Tooltip(frame.Text("命令与状态") + " · ⌘⇧K").Clicked() {
					r.emit(logview.OpenCommands, "", "", "button", false)
				}
				r.filter(c, "source")
				if r.button(c, "refresh", frame.Text("更新诊断快照")).Disabled(v.ReadBusy).Clicked() {
					r.emit(logview.Refresh, "", "", "button", false)
				}
				if r.button(c, "copy", frame.Text("复制诊断")).Clicked() {
					r.emit(logview.Copy, "", "filtered", "button", false)
				}
				r.menu(c, "export", frame.Text("导出"), logview.Export, "", []logview.Choice{{Value: "filtered", Label: frame.Text("当前筛选快照"), Disabled: v.ExportBusy}, {Value: "bundle", Label: frame.Text("完整诊断包"), Disabled: v.ExportBusy}}, "")
				r.menu(c, "clean", frame.Text("清理"), logview.Clean, "", []logview.Choice{{Value: "expired", Label: frame.Text("清理过期日志"), Disabled: v.ReadBusy}, {Value: "all", Label: frame.Text("清空所有日志")}}, "")
				if r.button(c.Key(v.Token+":close"), "close", frame.Text("关闭")).Clicked() {
					r.emit(logview.Close, "", "", "button", false)
				}
			})
			ui.Row(c).FillWidth().MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
				r.searchField(c)
				r.filterMenu(c)
				if r.button(c, "settings", frame.Text("日志设置")).Clicked() {
					r.emit(logview.OpenSettings, "", "", "button", false)
				}
			})
			ui.Row(c).FillWidth().MinWidth(0).Height(22).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, v.Warning).FontSize(11).TextColor(c.Theme().Warning).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(v.Warning)
				ui.Text(c, v.Status).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Grow(1).TextAlign(ui.End).Tooltip(v.Status)
				if v.FromOperations && ui.Button(c.Key(v.Token+":operations"), frame.Text("返回操作历史")).Height(22).Padding(0, 7).Shrink(0).Clicked() {
					r.emit(logview.OpenOperations, "", "", "button", false)
				}
				following := stdwidgets.SnapshotPosition(&r.list).Following
				if first {
					following = v.Following
				}
				if ui.Checkbox(c.Key(v.Token+":follow"), &following, frame.Text("跟随最新")).Shrink(0).Changed() {
					r.emit(logview.Follow, "", "", "button", following)
				}
			})
			if len(frame.Rows()) == 0 && !v.ReadBusy {
				ui.Column(c).FillWidth().Grow(1).MinHeight(0).Justify(ui.Center).AlignItems(ui.Center).Gap(8).Children(func() {
					if !v.Filtered {
						ui.Text(c, frame.Text("暂无日志")).TextColor(c.Theme().TextMuted)
						return
					}
					ui.Text(c, frame.Text("暂无匹配日志")).FontSize(12).TextColor(c.Theme().TextMuted)
					if ui.Button(c.Key(v.Token+":clear-filters"), frame.Text("清除全部日志条件")).Clicked() {
						r.emit(logview.ClearFilters, "", "", "button", false)
					}
				})
			} else {
				r.listView(c, w < 740)
			}
			ui.Text(c, frame.Text("导出前请检查记录中的路径、参数和正文。")).FontSize(11).FillWidth()
		})
	})
	if v.Open && !open {
		r.emit(logview.Close, "", "", "internal", false)
	}
	_, reading, _ := r.ConsoleReading()
	r.report.HasReading = true
	r.report.Reading = reading
	return r.drain()
}
func (r *Runtime) ConsoleReading() (string, Reading, bool) {
	if r == nil || !r.mounted {
		return "", Reading{}, false
	}
	position := stdwidgets.SnapshotPosition(&r.list)
	if r.restorePending {
		return r.scene, Reading{Position: r.restorePosition, Anchor: r.restoreAnchor, Version: r.restoreVersion}, true
	}
	anchor := ""
	rows := r.consoleRows
	if position.Row >= 0 && position.Row < len(rows) {
		anchor = rows[position.Row].Key
	}
	return r.scene, Reading{Position: position, Anchor: anchor, Version: r.restoreVersion}, true
}
