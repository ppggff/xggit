package filetreeui

import "xggit/internal/stdwidgets"

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"strings"
	"xggit/internal/filetreecommand"
	"xggit/internal/filetreeview"
	"xggit/internal/viewui"
)

func (r *Runtime) Render(c *ui.Context, frame filetreeview.Snapshot, menus filetreecommand.Client) Report {
	v := frame.Values()
	p := r.panes[v.Scene]
	if p == nil {
		p = &pane{}
		r.panes[v.Scene] = p
	}
	p.mount(frame)
	c = c.Key(v.Scene)
	area := ui.Column(c).Fill().MinWidth(0).Padding(0, 5, 5).Gap(3)
	width := area.Bounds().W
	if width <= 0 {
		c.After(0)
	}
	area.Children(func() {
		ui.Row(c).FillWidth().MinWidth(0).MinHeight(viewui.ToolbarMinHeight).AlignItems(ui.Center).Gap(4).Children(func() {
			style := frame.Style()
			edit := viewui.TextInput(c, v.Input.Key, v.Input.Lifetime, v.Input.Value, viewui.TextDecoration{Decorated: style.InputDecorated, Border: style.InputBorder})
			placeholder := v.Input.Placeholder
			if space := edit.Element.Bounds().W; space > 0 {
				for _, shorter := range []string{v.Input.Short, v.Input.Minimal, ""} {
					need, _ := c.MeasureText(0, ui.Span{Text: placeholder, Font: style.Font, Size: max(c.Theme().FontSize, style.FontSize)})
					if need+14 <= space {
						break
					}
					placeholder = shorter
				}
			}
			input := viewui.Typeface(edit.Element, style.Font, style.FontSize).ReadOnly(v.Loading).MinWidth(0).Shrink(1).Grow(1).Label(v.Input.Label).Placeholder(placeholder).Tooltip(v.Input.Tooltip)
			p.report.Inputs = append(p.report.Inputs, Input{v.Input.Key, input})
			input.OnSubmit(func() {
				if !p.composing && v.Directory {
					p.submitted = true
				}
			})
			p.composing = input.Composing()
			input.HandleInput(func(event ui.InputEvent) bool {
				return p.composing && event.Kind == ui.InputKeyDown && event.Mods == 0 && (event.Key == ui.KeyEnter || event.Key == ui.KeyEscape || event.Key == ui.KeyUp || event.Key == ui.KeyDown)
			})
			if input.Changed() {
				p.action(filetreeview.Input, "", "", edit.Value, "button")
			}
			if v.Input.Value != "" {
				p.button(c.Key("clear"), v.Clear)
			}
			if v.Directory {
				p.button(c.Key("scope"), v.Scope)
			}
			arrange := ui.ButtonBase(c.Key("arrange")).Label(frame.Text("排列")).Padding(3, 5).Radius(3).Shrink(0).Menu(func(menu *ui.Menu) {
				p.menu(menu, "", v.Arrange)
				p.columnEditorMenu(menu, "调整列布局")
			})
			if arrange.Hovered() || arrange.FocusVisible() {
				arrange.Background(c.Theme().SurfaceHover)
			}
			arrange.Children(func() {
				viewui.Typeface(ui.Text(c, frame.Text("排列")+" ▾").SingleLine().FontSize(11), style.Font, style.FontSize).TextColor(c.Theme().Text)
			})
		})
		if v.Error != "" {
			ui.Text(c, v.Error).SingleLine().Ellipsis("…").FillWidth().TextColor(c.Theme().Danger).Tooltip(v.Error)
		}
		if v.Retry.Key != "" {
			p.button(c.Key("retry"), v.Retry)
		}
		viewport := ui.Column(c.Key("file-viewport")).Grow(1).FillWidth().MinHeight(0).Clip()
		viewport.Children(func() {
			showStats := p.showColumns || !v.Loading && p.columnResize.Active(c, viewport)
			changed := showStats != p.showStats
			if changed {
				p.showStats = showStats
				c.Invalidate()
			}
			p.outline(c, showStats, menus)
			p.columnResize.Render(c, viewport, &p.tree.List.Columns, v.Token, !changed && !v.Loading && p.tree.Rows() > 0)
			if v.StatisticsHint != "" {
				ui.Text(c.Key("statistics-status"), v.StatisticsHint).Role(ui.RoleStatus).Absolute().Bottom(3).Right(14).
					MaxWidth(max(0, width-24)).PassThrough().Padding(3, 6).Radius(3).Background(c.Theme().Surface).
					SingleLine().Ellipsis("…").TextColor(c.Theme().TextMuted)
			}
		})
	})
	if p.submitted {
		query := v.Input.Value
		actions := p.report.Actions[:0]
		for _, action := range p.report.Actions {
			if action.Kind == filetreeview.Input {
				query = action.Value
			} else {
				actions = append(actions, action)
			}
		}
		p.report.Actions = actions
		p.action(filetreeview.Submit, "", "", query, "button")
		p.submitted = false
	}
	report := p.report
	p.report = Report{}
	report.Scene = v.Scene
	report.Rows = v.Reading.Rows
	report.Reading = p.reading()
	report.Focused, report.FocusWithin = p.tree.List.Focused(c), p.tree.List.FocusWithin(c)
	if !stdwidgets.PointerHeld(c) && !p.columnsPending && (!slices.Equal(report.Reading.ColumnOrder, v.Reading.ColumnOrder) || !slices.Equal(report.Reading.ColumnWidths, v.Reading.ColumnWidths)) {
		report.HasColumns = true
		p.columnsPending = true
	}
	return report
}
func (p *pane) icon(c *ui.Context, name string, selected bool) {
	icon := p.frame.Icon(name)
	color := icon.Color
	if selected {
		color = p.frame.Style().SelectedIcon
	}
	ui.Icon(c, icon.Image).Size(14, 14).Shrink(0).TextColor(color)
}
func (p *pane) button(c *ui.Context, control filetreeview.Control) {
	if control.Key == "" {
		return
	}
	button := ui.ButtonBase(c.Key(control.Key)).Role(ui.RoleButton).Label(control.Label).Tooltip(control.Tooltip).Disabled(control.Disabled).Padding(3, 5).Radius(3)
	if control.Selected {
		button.Background(c.Theme().Accent)
	} else if button.Hovered() || button.FocusVisible() {
		button.Background(c.Theme().SurfaceHover)
	}
	button.Children(func() {
		if control.Icon != "" {
			p.icon(c, control.Icon, control.Selected)
		} else {
			ui.Text(c, control.Label).FontSize(11).SingleLine()
		}
	})
	if button.Clicked() {
		p.action(filetreeview.ControlAction, control.Key, "", "", "button")
	}
}

// Keep the disclosure and folder icon in one native outline hit area.
// The negative margins reclaim table padding without increasing row height.
func (p *pane) filePrefix(c *ui.Context, r ui.OutlineRow) {
	if p.values.Flat {
		return
	}
	const arrowSize, iconSize, gap = 12, 14, 4
	const inset, between = (viewui.TreeStep - arrowSize) / 2, viewui.TreeStep - (arrowSize+iconSize)/2
	start := float32(r.Depth)*viewui.TreeStep + 1 - c.Theme().Space(2.5)
	if !r.Branch {
		r.Arrow().Width(viewui.TreeStep).MarginStart(start)
		return
	}
	pad := c.Theme().Space(1.5)
	height := max(16, p.frame.Style().FontSize+4)
	hit := r.Arrow().Row().AlignItems(ui.Center).Size(2*viewui.TreeStep+gap, height+2*pad).MarginY(-pad).MarginStart(start).PaddingStart(inset).Gap(between)
	name := "forward"
	if r.Open {
		name = "down"
	}
	color := c.Theme().TextMuted
	if hit.Hovered() {
		color = c.Theme().Text
	}
	hit.Children(func() {
		ui.Icon(c, p.frame.Icon(name).Image).Size(arrowSize, arrowSize).Shrink(0).TextColor(color).PassThrough()
		p.icon(c, "folder", false)
	})
}

func (p *pane) outline(c *ui.Context, showStats bool, menus filetreecommand.Client) {
	frame, v := p.frame, p.values
	roots := frame.Roots()
	syncCursor := func() {
		row := -1
		if v.CurrentPath != "" {
			row = p.visibleRow(roots, v.CurrentPath)
		}
		p.tree.List.Choose(row)
	}
	if !v.Loading && p.cursor < 0 {
		syncCursor()
		if p.revealCurrent && p.cursor >= 0 {
			p.tree.List.ScrollIntoView(p.cursor)
			p.revealCurrent = false
		}
	}
	if p.revealSerial != v.Reading.RevealSerial {
		if v.Reading.Anchor == "" {
			p.revealSerial = v.Reading.RevealSerial
		} else if row := p.visibleRow(roots, v.Reading.Anchor); row >= 0 {
			position := v.Reading.Position
			position.Row = row
			stdwidgets.RestorePosition(&p.tree.List, position)
			p.revealSerial = v.Reading.RevealSerial
		}
	}
	statusWidth, _ := c.MeasureText(0, ui.Span{Text: frame.Text("状态"), Size: c.Theme().FontSize, Weight: 600})
	// With an automatic layout, the compact row uses all the available width.
	columns := []ui.TableColumn{{ID: "name", Title: "", Fixed: !showStats}}
	p.tree.List.HeaderCell = func(header ui.Element, column int) {
		if column == 0 {
			p.columnResize.Measure(header, columns[column], frame.Text("调整文件名列宽"))
		}
	}
	if showStats {
		columns = append(columns, ui.TableColumn{ID: "status", Title: frame.Text("状态"), Width: max(28, statusWidth+12), Align: ui.Center, Fixed: true})
	}
	if showStats {
		numbers := p.statsWidth(c)
		binary, _ := c.MeasureText(0, ui.Span{Text: frame.Text("二进制"), Size: 10.5})
		header, _ := c.MeasureText(0, ui.Span{Text: frame.Text("行数"), Size: c.Theme().FontSize, Weight: 600})
		columns = append(columns, ui.TableColumn{ID: "stats", Title: frame.Text("行数"), Width: max(numbers, binary, header) + 12, Align: ui.End, Fixed: true})
	}
	var tree ui.Element
	viewui.ListTypeface(c, v.NoRowHover, frame.Style().Font, frame.Style().FontSize).Grow(1).FillWidth().Children(func() {
		p.tree.Prefix = func(r ui.OutlineRow) { p.filePrefix(c, r) }
		tree = ui.OutlineTable(c.Key("file-outline"), &p.tree, columns, roots, func(key string) []string { return frame.Children(key) }, func(key string, column int) {
			node, ok := frame.Node(key)
			if !ok {
				return
			}
			selected := p.cursor >= 0 && p.cursor < p.tree.Rows() && p.tree.Item(p.cursor) == key
			if column == 2 {
				if !node.Folder && (node.ShowStats || node.Status != "" || node.Stats.Known) {
					p.stats(c, node, selected)
				}
				return
			}
			if column == 1 {
				if !node.Folder {
					color := node.StatusColor
					if selected {
						color = node.SelectedStatusColor
					}
					tip := node.StatusTooltip
					if !showStats && node.Stats.Known {
						if node.Stats.Binary {
							tip += "\n" + frame.Text("二进制文件不统计文本行数")
						} else {
							tip += fmt.Sprintf("\n+%d −%d", node.Stats.Added, node.Stats.Deleted)
						}
					}
					ui.Text(c, node.Status).Font("monospace").FontSize(10.5).FontWeight(500).TextColor(color).Tooltip(tip)
				}
				return
			}
			row := ui.Row(c).FillWidth().MinWidth(0).Height(max(16, frame.Style().FontSize+4)).AlignItems(ui.Center).Gap(4).ContextMenu(func(menu *ui.Menu) {
				if !v.Loading {
					p.menu(menu, key, menus.Menu(key))
					p.columnEditorMenu(menu, "拖动调整列宽")
				}
			})
			row.Children(func() {
				if !showStats && !node.Folder && node.Status != "" {
					color := node.StatusColor
					if selected {
						color = node.SelectedStatusColor
					}
					viewui.TreeSlot(c).Children(func() {
						ui.Text(c, node.Status).Font("monospace").FontSize(10.5).TextColor(color).Tooltip(node.StatusTooltip)
					})
				} else if !node.Folder {
					viewui.TreeSlot(c).Children(func() { p.icon(c, node.Icon, selected) })
				}
				name := ui.Row(c).Grow(1).Basis(0).MinWidth(0).Clip()
				name.Children(func() {
					label := compactDirectoryLabel(node, showStats)
					style := frame.Style()
					size := max(float32(11), style.FontSize)
					if v.Flat && !node.Folder {
						label = viewui.FileLabel(c, label, node.PathHint, name.Bounds().W, size, style.Font)
					} else if node.Folder && strings.Contains(label, "/") {
						label = viewui.MiddleFit(c, node.Label, name.Bounds().W, size)
					}
					spans := []ui.Span{{Text: label}}
					if pos := strings.LastIndexByte(label, '/'); v.Flat && !node.Folder && pos >= 0 && !selected {
						spans = []ui.Span{{Text: label[:pos+1], Color: c.Theme().TextMuted}, {Text: label[pos+1:]}}
					}
					viewui.Typeface(ui.RichText(c, spans...).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Grow(1).FontSize(11), style.Font, style.FontSize).FontWeight(400).Tooltip(node.Tooltip)
				})
				if !showStats && !node.Folder && (node.ShowStats || node.Status != "" || node.Stats.Known) {
					p.inlineStats(c, node, selected, row.Bounds().W)
				}
			})
		}).Grow(1).FillWidth().Label(frame.Text("文件列表"))
	})

	// Keep the native table mounted across result changes. A press still
	// belongs to the original comparison, even if both lists have that path.
	tree.ObserveInput(func(event ui.InputEvent) {
		if event.Button != 0 {
			return
		}
		switch event.Kind {
		case ui.InputPointerDown:
			p.pressTarget, p.pressCanceled, p.released = v.TargetKey, v.Loading, false
		case ui.InputPointerUp:
			p.released = true
			p.pressCanceled = p.pressCanceled || event.Canceled
		}
	})
	if !p.showColumns {
		tree.Margin(-(c.Theme().Space(8) + 1), 0, 0, 0)
	}
	changed := tree.Changed()
	changes := p.expansionChanges()
	blocked := v.Loading || p.released && (p.pressCanceled || p.pressTarget != v.TargetKey)
	p.released = false
	if blocked {
		if len(changes) > 0 || changed {
			p.resetOpen = true
			syncCursor()
			c.Invalidate()
		}
		return
	}
	if len(changes) > 0 {
		p.action(filetreeview.Expand, "", "", "", "button")
		p.report.Actions[len(p.report.Actions)-1].Changes = changes
	}
	if changed && p.cursor >= 0 && p.cursor < p.tree.Rows() {
		key := p.tree.Item(p.cursor)
		node, ok := frame.Node(key)
		if ok && !node.Folder && key != v.CurrentPath {
			p.action(filetreeview.SelectFile, "", key, "", "button")
		}
	}
}
func (p *pane) stats(c *ui.Context, node filetreeview.Node, selected bool) {
	secondary := c.Theme().TextMuted
	if selected {
		secondary = c.Theme().AccentText
	}
	if !node.Stats.Known {
		ui.Text(c, "—").Shrink(0).FontSize(10).TextColor(secondary).Tooltip(p.frame.Text("未读取行数；选择文件后更新，无明确比较的文件不统计"))
		return
	}
	if node.Stats.Binary {
		ui.Text(c, p.frame.Text("二进制")).Shrink(0).FontSize(10.5).TextColor(secondary).Tooltip(p.frame.Text("二进制文件不统计文本行数"))
		return
	}
	added, deleted := node.AddedColor, node.DeletedColor
	if selected {
		added, deleted = node.SelectedAddedColor, node.SelectedDeletedColor
	}
	widths := p.statsWidths(c)
	ui.Row(c).Gap(statsGap).Shrink(0).AlignItems(ui.Center).Tooltip(p.frame.Text("文件行数 · 按当前比较与忽略空白设置统计；与单栏/双栏和上下文展开无关")).Children(func() {
		if node.Stats.Added == 0 && node.Stats.Deleted == 0 {
			ui.Text(c, "0").Font("monospace").FontSize(10.5).TextColor(secondary)
			return
		}
		for i, count := range []int{node.Stats.Added, node.Stats.Deleted} {
			if widths[i] == 0 && count == 0 {
				continue
			}
			cell := ui.Row(c).MinWidth(widths[i]).Shrink(0).Justify(ui.End)
			if count == 0 {
				continue
			}
			sign, tip, color := "+%d", "新增 %d 行", added
			if i == 1 {
				sign, tip, color = "−%d", "删除 %d 行", deleted
			}
			cell.Children(func() {
				ui.Text(c, fmt.Sprintf(sign, count)).SingleLine().Font("monospace").FontSize(10.5).TextColor(color).Tooltip(fmt.Sprintf(p.frame.Text(tip), count))
			})
		}
	})
}

const statsGap float32 = 8

// Additions and deletions keep one column each, as wide as the longest number.
func (p *pane) statsWidths(c *ui.Context) (widths [2]float32) {
	for i, text := range []string{p.values.AddedWidest, p.values.DeletedWidest} {
		if text != "" {
			w, _ := c.MeasureText(0, ui.Span{Text: text, Font: "monospace", Size: 10.5})
			widths[i] = float32(int(w) + 1)
		}
	}
	return widths
}

func (p *pane) statsWidth(c *ui.Context) float32 {
	widths := p.statsWidths(c)
	if widths[0] > 0 && widths[1] > 0 {
		return widths[0] + statsGap + widths[1]
	}
	return widths[0] + widths[1]
}
func (p *pane) expansionChanges() []filetreeview.Expansion {
	before := map[string]bool{}
	for _, key := range p.values.Expanded {
		before[key] = true
	}
	changes := map[string]bool{}
	for key := range p.tree.Open.All() {
		if !before[key] {
			changes[key] = true
		}
	}
	for key := range before {
		if !p.tree.Open.Has(key) {
			changes[key] = false
		}
	}
	if len(changes) == 0 {
		return nil
	}
	keys := []string{}
	for key := range changes {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
	if p.cursor >= 0 && p.cursor < p.tree.Rows() {
		cursor := p.tree.Item(p.cursor)
		if node, ok := p.frame.Node(cursor); ok && node.Folder {
			keys = append([]string{cursor}, keys...)
		}
	}
	var result []filetreeview.Expansion
	for _, key := range keys {
		node, ok := p.frame.Node(key)
		if !ok || !node.Folder {
			continue
		}
		expanded := p.tree.Open.Has(key)
		all := true
		descendants := []string{key}
		for i := 0; i < len(descendants); i++ {
			for _, child := range p.frame.Children(descendants[i]) {
				if item, ok := p.frame.Node(child); ok && item.Folder {
					descendants = append(descendants, child)
					if p.tree.Open.Has(child) != expanded {
						all = false
					}
				}
			}
		}
		hasChange := false
		for _, path := range descendants {
			if _, exists := changes[path]; exists {
				hasChange = true
				break
			}
		}
		if !hasChange {
			continue
		}
		if !all {
			if _, changed := changes[key]; !changed {
				continue
			}
		}
		if all {
			for _, path := range descendants {
				delete(changes, path)
			}
		} else {
			delete(changes, key)
		}
		result = append(result, filetreeview.Expansion{Target: key, Expanded: expanded, Recursive: all && len(descendants) > 1})
	}
	return result
}
func renderMenu(menu *ui.Menu, items []filetreeview.MenuItem) string {
	chosen := ""
	for _, item := range items {
		if item.Separator {
			menu.Separator()
			continue
		}
		if len(item.Children) > 0 {
			menu.Submenu(item.Label, func(child *ui.Menu) {
				if key := renderMenu(child, item.Children); key != "" {
					chosen = key
				}
			})
			continue
		}
		if menu.Item(item.Label).Disabled(item.Disabled).Checked(item.Checked).Chosen() {
			chosen = item.Key
		}
	}
	return chosen
}
func menuContains(items []filetreeview.MenuItem, key string) bool {
	for _, item := range items {
		if item.Key == key && !item.Disabled {
			return true
		}
		if menuContains(item.Children, key) {
			return true
		}
	}
	return false
}
func (p *pane) columnEditorMenu(menu *ui.Menu, label string) {
	menu.Separator()
	if menu.Item(p.frame.Text(label)).Checked(p.showColumns).Chosen() {
		p.showColumns = !p.showColumns
	}
}

func (p *pane) menu(menu *ui.Menu, path string, items []filetreeview.MenuItem) {
	chosen := renderMenu(menu, items)
	if chosen == "" {
		p.opening, p.openingToken, p.openingPath = items, p.values.Token, path
		return
	}
	if p.openingPath != path || !menuContains(p.opening, chosen) {
		p.report.Error = "文件菜单目标已变化"
		return
	}
	p.report.Actions = append(p.report.Actions, Action{Kind: filetreeview.MenuAction, Scene: p.scene, Token: p.openingToken, Key: chosen, Target: path, Source: "menu"})
	p.opening = nil
	p.openingToken, p.openingPath = "", ""
}

// Only compressed directory labels are shortened; file names keep all available width.
func compactDirectoryLabel(node filetreeview.Node, wide bool) string {
	if wide || !node.Folder || len(node.Label) < 28 {
		return node.Label
	}
	parts := strings.Split(node.Label, "/")
	if len(parts) < 3 {
		return node.Label
	}
	return parts[0] + "/…/" + strings.Join(parts[len(parts)-2:], "/")
}

// On exceptionally narrow/deep rows keep a readable name instead of allowing
// unshrinkable large counts to consume it. Exact counts remain in the tooltip.
func (p *pane) inlineStats(c *ui.Context, node filetreeview.Node, selected bool, width float32) {
	if node.Stats.Known && !node.Stats.Binary && width > 0 {
		parts := []string{}
		if node.Stats.Added != 0 {
			parts = append(parts, fmt.Sprintf("+%d", node.Stats.Added))
		}
		if node.Stats.Deleted != 0 {
			parts = append(parts, fmt.Sprintf("−%d", node.Stats.Deleted))
		}
		text := strings.Join(parts, " ")
		measured := p.statsWidth(c)
		if measured > max(float32(16), width-90) {
			sign := "±"
			if len(parts) == 1 {
				sign = "+"
				if node.Stats.Deleted != 0 {
					sign = "−"
				}
			}
			color := c.Theme().TextMuted
			if selected {
				color = c.Theme().AccentText
			}
			ui.Text(c, sign).Shrink(0).Font("monospace").FontSize(10.5).TextColor(color).Tooltip(text)
			return
		}
	}
	p.stats(c, node, selected)
}
