package historyui

import (
	"fmt"
	"github.com/egoist/mygo/ui"

	"xggit/internal/historycommand"
	"xggit/internal/historyview"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewui"
)

func (p *pane) comparisonFooter(c *ui.Context, v historyview.Values, width float32) {
	if !v.ComparisonOpen {
		ui.Row(c).Padding(3, 6).Gap(6).AlignItems(ui.Center).Children(func() {
			for _, back := range v.LoadControls {
				p.control(c, v, back)
			}
			p.control(c, v, v.Compare)
			ui.Box(c).Grow(1)
			p.control(c, v, v.Compact)
		})
		return
	}
	measure := func(s string) float32 { w, _ := c.MeasureText(0, ui.Span{Text: s}); return w + 20 }
	required := measure("▾ "+v.Compare.Label) + measure(v.SelectionWarning) + 12
	for _, items := range [][]historyview.Control{v.LoadControls, v.ScopeControls} {
		for _, control := range items {
			required += measure(control.Label)
		}
	}
	// Long paths have a dedicated line and never displace the counts.
	counts := v.SelectionWarning
	if v.ComparisonPath != "" || v.ComparisonNotice != "" || v.FilterCount != "" {
		required -= measure(counts) - measure(v.ComparisonCount)
		counts = v.ComparisonCount
	}
	narrow := width < required
	ui.Column(c).Padding(3, 6).Gap(2).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(4).FillWidth().Children(func() {
			toggle := v.Compare
			if narrow {
				counts = v.ComparisonCount
				if len(v.LoadControls) > 0 {
					back := v.LoadControls[0]
					back.Label = p.frame.Text("返回")
					p.control(c, v, back)
				}
				label := p.frame.Text("范围")
				var items []historyview.MenuItem
				for i, control := range v.ScopeControls {
					items = append(items, historyview.MenuItem{Key: control.Key, Label: control.Label, Checked: control.Selected, Disabled: control.Disabled})
					if control.Selected && width > 360 {
						label = p.frame.Text([]string{"共同提交", "当前文件"}[i])
					}
				}
				p.menuButton(c, v, v.TargetKey+":comparison-scope:"+v.Token, label, items).Shrink(0)
				toggle.Label = p.frame.Text("收起")
			} else {
				for _, items := range [][]historyview.Control{v.LoadControls, v.ScopeControls} {
					for _, control := range items {
						p.control(c, v, control)
					}
				}
			}
			ui.Text(c, counts).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Tooltip(v.SelectionWarning)
			p.control(c, v, toggle)
		})
		if v.FilterCount != "" || v.ComparisonPath != "" || v.ComparisonNotice != "" {
			ui.Row(c).AlignItems(ui.Center).Padding(1, 5).Gap(8).FillWidth().Children(func() {
				for _, text := range []string{v.FilterCount, v.ComparisonNotice} {
					if text != "" {
						ui.Text(c, text).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").Tooltip(v.SelectionWarning)
					}
				}
				if path := v.ComparisonPath; path != "" {
					available := width - 28
					for _, text := range []string{v.FilterCount, v.ComparisonNotice} {
						if text != "" {
							available -= measure(text)
						}
					}
					label := viewui.MiddleFit(c, path, max(1, available), 11)
					ui.Text(c, label).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().MinWidth(0).Ellipsis("…").Tooltip(path)
				}
			})
		}
	})
}

func (r *Runtime) Render(c *ui.Context, frame historyview.Snapshot, commands historycommand.Client) Report {
	scene := frame.Scene()
	p := r.panes[scene]
	if p == nil {
		p = &pane{}
		r.panes[scene] = p
	}
	p.mount(frame)
	v := p.values
	p.commands = commands
	// The list's handle already knows whether the committed table or
	// a descendant had focus. Read it before binding the replacement.
	// A separate FocusBind on a pane field keeps that pane in the
	// window's focus registry even after the scene is retired.
	focused := p.list.Handle.FocusWithin(c)
	c = c.Key(v.Scene)
	area := ui.Column(c).Fill().MinWidth(0)
	width := area.Bounds().W
	if width <= 0 {
		width, _ = c.Size()
	}
	if width <= 0 {
		width = 1100
	}
	if window, _ := c.Size(); window > 0 {
		width = min(width, window)
	}
	area.Children(func() {
		p.toolbar(c, v, width)
		if !v.ConditionsHidden && len(v.Conditions) > 0 && !(len(v.Conditions) == 1 && v.Conditions[0].Applied) {
			p.conditions(c, v, width)
		}
		if v.FiltersOpen {
			p.filters(c, v, width)
		}
		if v.FileHistory {
			ui.Row(c).FillWidth().Padding(2, 5).Gap(12).Children(func() {
				only, follow := v.OnlyFile, v.Follow
				if ui.Checkbox(c.Key(v.OnlyFileControl.Key), &only, v.OnlyFileControl.Label).Changed() {
					p.action(v, historyview.Check, v.OnlyFileControl.Key, "only-file", "", "", "button", only)
				}
				if ui.Checkbox(c.Key(v.FollowControl.Key), &follow, v.FollowControl.Label).Changed() {
					p.action(v, historyview.Check, v.FollowControl.Key, "follow", "", "", "button", follow)
				}
			})
		}
		if v.JobError != "" || len(v.JobControls) > 0 {
			ui.Row(c).FillWidth().Padding(3, 5).Gap(5).AlignItems(ui.Center).Children(func() {
				if v.JobError != "" {
					ui.Text(c, v.JobError).SingleLine().Ellipsis("…").MinWidth(0).Grow(1).TextColor(c.Theme().Danger).Tooltip(v.JobError)
				}
				for _, control := range v.JobControls {
					p.control(c, v, control)
				}
			})
		}
		var empty ui.Element
		if frame.Count() == 0 && v.Empty != "" {
			empty = ui.Text(c, v.Empty).TextColor(c.Theme().TextMuted).Padding(8).FillWidth()
		}
		viewport := ui.Column(c.Key("history-viewport")).Grow(1).FillWidth().MinHeight(0).Clip()
		viewport.Children(func() {
			p.table(c, v, width, focused)
			if empty.Valid() && p.list.Focused(c) {
				ink := c.Theme().Focus
				empty.DrawOver(func(painter *ui.Painter, rect ui.Rect) {
					painter.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: rect.W, H: 2}, ink, 0)
				})
			}
			p.columnResize.Render(c, viewport, &p.list.Columns, v.Token, frame.Count() > 0 && p.spacingScope == "")
			graphWidth := p.graphViewport
			if graphWidth <= 0 {
				graphWidth = 140
			}
			canvas := historyview.GraphCanvasWidth(v.Lanes, v.GraphLaneSpacing)
			if canvas > graphWidth {
				p.graphScroll.X = min(max(float32(0), p.graphScroll.X), canvas-graphWidth)
				thumbWidth := min(graphWidth, max(float32(18), graphWidth*graphWidth/canvas))
				travel := graphWidth - thumbWidth
				left := p.graphWindowX - viewport.Bounds().X
				thumb := ui.ButtonBase(c.Key("graph-scroll")).Absolute().Left(left + p.graphScroll.X/(canvas-graphWidth)*travel).Bottom(0).Width(thumbWidth).Height(5).Radius(2).Background(c.Theme().Border).Label(frame.Text("分支图横向滚动")).Tooltip(frame.Text("横向滚动查看分支图"))
				if dx, _, drag := thumb.Dragged(); drag {
					if travel > 0 {
						p.graphScroll.X = min(max(float32(0), p.graphScroll.X+dx*(canvas-graphWidth)/travel), canvas-graphWidth)
					}
				}
				step := float32(historyview.NormalizeGraphLaneSpacing(v.GraphLaneSpacing))
				thumb.OnShortcut(0, ui.KeyLeft, func() { p.graphScroll.X = max(float32(0), p.graphScroll.X-step) })
				thumb.OnShortcut(0, ui.KeyRight, func() { p.graphScroll.X = min(canvas-graphWidth, p.graphScroll.X+step) })
			} else {
				p.graphScroll.X = 0
			}
		})
		if v.FixedComparison {
			p.comparisonFooter(c, v, width)
		} else if len(v.LoadControls) > 0 || v.Compare.Key != "" || v.SelectionWarning != "" {
			ui.Row(c).Padding(3, 6).Gap(6).AlignItems(ui.Center).Children(func() {
				for _, control := range v.LoadControls {
					p.control(c, v, control)
				}
				if v.Compare.Key != "" {
					p.control(c, v, v.Compare)
				}
				if v.SelectionWarning != "" {
					ui.Text(c, v.SelectionWarning).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(v.SelectionWarning)
				}
			})
		}
	})
	p.spacingDialog(c)
	if p.submitKey != "" {
		p.action(v, historyview.Button, p.submitKey, "", "", "", "button", false)
		p.submitKey = ""
	}
	report := p.report
	p.report = Report{}
	report.Scene = v.Scene
	report.Reading = p.reading()
	report.GraphViewport = p.graphViewport
	if !stdwidgets.PointerHeld(c) && !p.columnsPending && !sameColumnLayout(report.Reading.Columns, v.Reading.Columns) {
		report.HasColumns = true
		p.columnsPending = true
	}
	return report
}
func (p *pane) toolbar(c *ui.Context, v historyview.Values, width float32) {
	primary := func() {
		modes := make([]viewui.ModeOption, len(v.SearchMode))
		icons := []string{"filter", "locate"}
		tips := []string{p.frame.Text("过滤：只显示匹配项"), p.frame.Text("定位：列表不变，跳到匹配项")}
		for i, mode := range v.SearchMode {
			modes[i] = viewui.ModeOption{Key: v.TargetKey + ":search-mode:" + fmt.Sprint(i), Icon: icons[i], Tooltip: tips[i], Accessible: p.frame.Text("搜索模式") + " · " + mode.Label, Selected: mode.Checked, Disabled: mode.Disabled}
		}
		if i := viewui.ModeSwitch(c.Key("search-mode"), p.frame.Text("搜索模式"), modes); i >= 0 {
			p.action(v, historyview.MenuAction, v.SearchMode[i].Key, "", "", "", "button", false)
		}
		style := p.frame.Style()
		group := viewui.SearchFieldGroup(c.Key("search-group"), viewui.TextDecoration{Decorated: style.InputDecorated, Border: style.InputBorder})
		group.Background(c.Theme().Surface).Children(func() {
			if v.ScopeLabel != "" {
				p.scopeLabel(c, v, width)
			}
			if !v.LocalSearch && len(v.Kinds) > 0 {
				p.searchKinds(c, v)
			}
			if !v.LocalSearch && v.Kind != "" && v.Kind != "commit" {
				if ui.Button(c.Key("clear-kind"), "×").Disabled(v.FindInputDisabled).Padding(1, 3).Height(viewui.SearchFieldButtonHeight).Label(p.frame.Text("恢复综合搜索")).Tooltip(p.frame.Text("移除类型，保留搜索草稿")).Clicked() {
					p.action(v, historyview.Edit, "", "kind", "commit", "", "button", false)
				}
			}
			if !v.LocalSearch {
				ui.Box(c).Width(1).Height(14).Background(c.Theme().Border)
			}
			scope := v.Scope
			if v.LocateMode || v.LocalSearch {
				scope = v.FindScope
			}

			input := p.textField(c, v, "query", v.Query).Description(scope).Grow(1).Shrink(1).Border(0, c.Theme().Border).Radius(0)
			if input.FocusVisible() {
				group.Border(1, c.Theme().Focus)
			}
			if v.SyntaxHint != "" {
				ui.Text(c, v.SyntaxHint).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(v.SyntaxHint)
			} else if v.Progress != "" {
				ui.Text(c, v.Progress).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(v.ProgressAction.Tooltip)
				p.control(c, v, v.ProgressAction).Height(viewui.SearchFieldButtonHeight)
			}
			if v.Pin.Key != "" {
				p.control(c, v, v.Pin).Height(viewui.SearchFieldButtonHeight)
			}
			if v.Query.Value != "" {
				p.control(c, v, v.ClearQuery)
			}
			if !v.LocalSearch && v.ShowRegexp {
				p.control(c, v, v.RegexpControl)
			}
			if !v.LocateMode && !v.LocalSearch && v.CodeRevision != "" {
				ui.Text(c, v.CodeRevision).Font("monospace").FontSize(10)
			}
			if v.LocateMode || v.LocalSearch {
				ui.Text(c, v.FindStatus).FontSize(10).TextColor(c.Theme().TextMuted).SingleLine().Tooltip(v.FindScope)
				for _, control := range v.Navigation {
					p.control(c, v, control)
				}
				p.control(c, v, v.Search)
			} else {
				p.control(c, v, v.Search)
				p.records(c, v)
			}
		})
	}
	secondary := func() {
		if !v.LocalSearch {
			for _, control := range v.ResultControls {
				p.control(c, v, control)
			}
			if !v.LocateMode {
				for _, control := range v.Navigation {
					p.control(c, v, control)
				}
			}
			if v.ConditionsHidden && v.HideConditions.Key != "" {
				p.control(c, v, v.HideConditions)
			}
		}
		if v.Shallow {
			ui.Text(c, p.frame.Text("浅克隆")).FontSize(10).TextColor(c.Theme().Warning).Tooltip(p.frame.Text("仅显示本地已有历史；更早提交未包含在此克隆中"))
		}
		ui.Text(c, v.Count).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MaxWidth(145).Tooltip(v.CountTooltip)
		ui.ButtonBase(c.Key(v.TargetKey+":more")).Menu(func(menu *ui.Menu) {
			if !v.LocalSearch {
				p.menuItems(menu, v, v.More)
				menu.Separator()
				if len(v.ResultMenu) > 0 {
					menu.Submenu(p.frame.Text("结果"), func(child *ui.Menu) { p.menuItems(child, v, v.ResultMenu) })
				}
			}
			if menu.Item(p.frame.Text("调整列布局")).Checked(p.showColumns).Chosen() {
				p.showColumns = !p.showColumns
			}
		}).Radius(3).Size(26, 24).Label(p.frame.Text("更多")).Tooltip(p.frame.Text("更多")).Children(func() { p.icon(c, "more").Size(16, 16) })
	}
	if width < 760 && !v.LocalSearch {
		viewui.ToolbarRow(c.Key("primary")).Children(primary)
		viewui.ToolbarRow(c.Key("secondary")).Children(secondary)
	} else {
		viewui.ToolbarRow(c.Key("primary")).Children(func() { primary(); secondary() })
	}

}
func (p *pane) filters(c *ui.Context, v historyview.Values, width float32) {
	dates := func() {
		ui.Text(c, p.frame.Text("起")).FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
		p.textField(c, v, "since", v.Since).Width(95)
		p.clearField(c, v, "since")
		ui.Text(c, p.frame.Text("止")).FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
		p.textField(c, v, "until", v.Until).Width(95)
		p.clearField(c, v, "until")
	}
	area := ui.Column(c).FillWidth()
	c.Root().OnShortcut(0, ui.KeyEscape, func() {
		composing := false
		for _, active := range p.composing {
			composing = composing || active
		}
		if !composing {
			p.action(v, historyview.Button, v.CloseFilters.Key, "", "", "", "shortcut", false)
		}
	})
	area.Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).Padding(2, 5).Gap(4).AlignItems(ui.Center).Children(func() {
			p.textField(c, v, "path", v.Path).Grow(1).Shrink(1)
			p.clearField(c, v, "path")
			if width >= 700 {
				dates()
			}
			p.control(c, v, v.AddFilter)
			ui.Box(c).Width(1).Height(14).Margin(0, 4).Background(c.Theme().Border)
			p.control(c.Key("close-filters"), v, v.CloseFilters)
		})
		if width < 700 {
			ui.Row(c).FillWidth().Padding(2, 5).Gap(4).AlignItems(ui.Center).Children(dates)
		}
	})
}
func (p *pane) records(c *ui.Context, v historyview.Values) {
	button := p.control(c, v, v.Records)
	open := v.RecordsOpen
	ui.Popover(c, button, &open, func() {
		ui.Column(c).Width(min(float32(440), max(float32(240), c.Root().Bounds().W-32))).Padding(7).Gap(5).Children(func() {
			var input ui.Element
			ui.Row(c).FillWidth().Children(func() {
				input = p.textField(c, v, "search-records", v.RecordFilter).Grow(1).Shrink(1)
				p.clearField(c, v, "search-records")
			})
			records := v.RecordsList
			ids := make([]string, len(records))
			for i, r := range records {
				ids[i] = r.Key
			}
			list, selected, reveal, submit := viewui.RecordList(c, button, input, v.RecordFilter.Value, ids, p.composing["search-records"])
			empty := p.frame.Text("没有搜索记录")
			if v.RecordFilter.Value != "" {
				empty = p.frame.Text("没有匹配的记录")
			}
			if submit && selected >= 0 {
				record := records[selected]
				if !(record.Disabled || record.Replay.Disabled) {
					p.action(v, historyview.Button, record.Replay.Key, "", "", "", "shortcut", false)
				}
			}
			list.Children(func() {
				if len(v.RecordsList) == 0 {
					ui.Text(c, empty).Padding(8).TextColor(c.Theme().TextMuted)
				}
				for i, record := range records {
					ui.Row(c.Key(record.Key)).FillWidth().MinWidth(0).Gap(4).AlignItems(ui.Center).Children(func() {
						b := ui.ButtonBase(c.Key(record.Replay.Key)).Role(ui.RoleButton).Label(record.Replay.Label).Disabled(record.Disabled).Grow(1).MinWidth(0).Shrink(1).Padding(5, 6).Radius(3).Tooltip(record.Tooltip)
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
							p.action(v, historyview.Button, record.Replay.Key, "", "", "", "button", false)
						}
						p.control(c, v, record.Star)
						p.control(c, v, record.Delete)
					})
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(c.Theme().Border)
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, p.frame.Text("↑↓ 选择 · ↵ 执行搜索")).FontSize(10).SingleLine().Ellipsis("…").Grow(1).MinWidth(0).TextColor(c.Theme().TextMuted)
				clear := v.RecordsClear
				if v.RecordFilter.Value == "" && !clear.Disabled && clear.Key != "" {
					type confirmation struct{ token string }
					confirm := ui.Local(input, "confirm-records", func() confirmation { return confirmation{} })
					ui.MenuButton(c.Key("records-clear"), clear.Label, func(m *ui.Menu) {
						if !m.Item(p.frame.Text("确认清除本仓库全部未收藏记录")).Chosen() {
							confirm.token = v.Token
							return
						}
						if confirm.token == v.Token {
							p.action(v, historyview.MenuAction, clear.Key, "", "", "", "menu", false)
						}
					}).Height(24).Shrink(0)
				}
			})
		})
	}).Label(p.frame.Text("搜索记录与收藏"))
	if open != v.RecordsOpen {
		p.action(v, historyview.RecordsPanel, "", "", "", "", "internal", open)
	}
}

func (p *pane) clearField(c *ui.Context, v historyview.Values, name string) {
	for _, field := range v.ClearFields {
		if field.Name == name {
			p.control(c, v, field.Control)
		}
	}
}
func (p *pane) conditions(c *ui.Context, v historyview.Values, width float32) {
	const height = viewui.SearchFieldButtonHeight
	ui.Row(c.Key("conditions")).FillWidth().MinWidth(0).AlignItems(ui.Start).Children(func() {
		p.conditionList(c, v, width-110)
		ui.Row(c).Shrink(0).Height(height+4).Padding(0, 5).Gap(2).AlignItems(ui.Center).Children(func() {
			if v.ClearConditions.Key != "" {
				p.control(c, v, v.ClearConditions).Height(height)
			}
			if v.HideConditions.Key != "" {
				p.control(c, v, v.HideConditions).Height(height)
			}
		})
	})
}
func (p *pane) conditionList(c *ui.Context, v historyview.Values, width float32) {
	const height = viewui.SearchFieldButtonHeight
	ui.Scroll(c).TrackScroll(&p.conditionScroll).Grow(1).MinWidth(0).MaxHeight(90).Label(p.frame.Text("当前筛选条件")).Children(func() {
		ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Gap(4).Padding(2, 5).Children(func() {
			seen := false
			for _, condition := range v.Conditions {
				if join := condition.Join; join.Key != "" {
					p.logicText(c, v, join.Key, join.Label, join.Tooltip, 0, false, join.Disabled, nil)
				} else if condition.Prefix != "" {
					ui.Text(c, condition.Prefix).FontSize(11).TextColor(c.Theme().TextMuted)
				}
				for _, g := range condition.OpenGroups {
					p.logicText(c, v, g.Key, g.Label, p.frame.Text("选择分组，右键编辑"), g.Depth, g.Active, false, g.Menu)
				}
				if condition.Alternative {
					if seen {
						ui.Text(c, "OR").FontSize(11).TextColor(c.Theme().TextMuted)
					}
					seen = true
				}
				fill := c.Theme().Surface
				if condition.Highlighted {
					fill = fill.Mix(c.Theme().Accent, .22)
				}
				ui.Row(c).Height(height).MinWidth(0).MaxWidth(max(float32(100), width-12)).Gap(0).AlignItems(ui.Center).Radius(3).Background(fill).Children(func() {
					b := ui.ButtonBase(c.Key(condition.Key)).Role(ui.RoleButton).Label(condition.Accessible).Disabled(condition.Disabled).MinWidth(0).MaxWidth(max(float32(60), width-34)).Shrink(1).Padding(3, 6).Gap(4).Radius(3).Tooltip(condition.Tooltip).ContextMenu(func(m *ui.Menu) { p.menuItems(m, v, condition.Menu) })
					if b.Hovered() || b.FocusVisible() {
						b.Background(c.Theme().SurfaceHover)
					}
					b.Children(func() {
						p.icon(c, condition.Icon)
						label := condition.Label
						if condition.IsPath {
							label = viewui.MiddleFit(c, label, max(50, width-86), 11)
						}
						ui.Text(c, label).FontSize(11).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
					})
					if b.Clicked() {
						key := condition.Key
						if b.ClickModifiers()&ui.Shift != 0 && condition.Mark != "" {
							key = condition.Mark
						}
						p.action(v, historyview.Button, key, "", "", "", "button", false)
					}
					p.control(c, v, condition.Remove)
				})
				for _, g := range condition.CloseGroups {
					p.logicText(c, v, g.Key, g.Label, p.frame.Text("选择分组，右键编辑"), g.Depth, g.Active, false, g.Menu)
				}
			}
		})
	})
}

// Plain, muted text. The invisible hit region keeps keyboard access and
// centers the glyph on the same line as the adjacent 22-point chips.
func (p *pane) logicText(c *ui.Context, v historyview.Values, key, label, tip string, level int, active, disabled bool, menu []historyview.MenuItem) {
	hit := ui.ButtonBase(c.Key(key+":"+label)).Role(ui.RoleButton).Label(label).Disabled(disabled).Height(viewui.SearchFieldButtonHeight).AlignItems(ui.Center).Justify(ui.Center).Padding(0, 2).Shrink(0).Tooltip(tip)
	if len(menu) > 0 {
		hit.ContextMenu(func(m *ui.Menu) { p.menuItems(m, v, menu) })
	}
	ink := c.Theme().TextMuted
	size := float32(11)
	if level != 0 {
		size = 14
		if level%3 == 2 {
			ink = ink.Mix(c.Theme().Accent, .55)
		}
		if level%3 == 0 {
			ink = ink.Mix(c.Theme().Success, .55)
		}
	}
	if active {
		ink = c.Theme().Accent
	} else if hit.Hovered() || hit.FocusVisible() {
		ink = ink.Mix(c.Theme().Text, .35)
	}
	hit.Children(func() {
		text := ui.Text(c, label).FontSize(size).TextColor(ink).SingleLine().PassThrough()
		if level != 0 {
			text.Margin(-1, 0, 1, 0)
		}
	})
	if hit.Clicked() {
		p.action(v, historyview.Button, key, "", "", "", "button", false)
	}
}

// scopeLabel stands in for the sidebar row while the sidebar is collapsed.
func (p *pane) scopeLabel(c *ui.Context, v historyview.Values, width float32) {
	label := ui.ButtonBase(c.Key("scope")).Label(v.ScopeLabel).Tooltip(v.ScopeTip).Height(viewui.SearchFieldButtonHeight).MaxWidth(min(float32(180), width*.25)).MinWidth(0).Shrink(0).Padding(0, 6).AlignItems(ui.Center)
	if len(v.ScopeMenu) > 0 {
		label.Role(ui.RoleButton).Menu(func(menu *ui.Menu) { p.menuItems(menu, v, v.ScopeMenu) })
	}
	label.Children(func() {
		ui.Text(c, v.ScopeLabel).FontSize(11).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).PassThrough()
	})
	ui.Box(c).Width(1).Height(14).Shrink(0).Background(c.Theme().Border)
}
