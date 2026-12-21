package historyui

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
	"xggit/internal/viewui"
)

func (p *pane) selection(mode string) {
	frame := p.frame
	v := p.values
	p.selectionSequence++
	selected := historyview.Selection{Reading: p.reading(), GraphViewport: p.graphViewport, Sequence: p.selectionSequence, Projection: v.Projection, Base: v.SelectionToken, Mode: mode, Source: "button"}
	if p.selectedRow >= 0 && p.selectedRow < frame.Count() {
		selected.Cursor = frame.OID(p.selectedRow)
	}
	if mode == "" {
		before := map[string]bool{}
		for _, id := range v.Selected {
			before[id] = true
		}
		if p.selected.Len() == 0 {
			selected.Mode = "clear"
		} else {
			all, changed, toggled := true, 0, ""
			for i := 0; i < frame.Count(); {
				first, on, last := i, p.selected.Has(frame.OID(i)), -1
				for i < frame.Count() && p.selected.Has(frame.OID(i)) == on {
					id := frame.OID(i)
					if before[id] != on {
						changed++
						toggled = id
						if last < 0 {
							first = i
						}
						last = i
					}
					if !on {
						all = false
					}
					i++
				}
				if last >= 0 {
					operation := "remove"
					if on {
						operation = "add"
					}
					selected.Ranges = append(selected.Ranges, historyview.Range{First: frame.OID(first), Last: frame.OID(last), Operation: operation})
				}
			}
			if all && p.selected.Len() == frame.Count() {
				selected.Mode = "all"
				selected.Ranges = nil
			} else if changed == 1 {
				selected.Mode, selected.Target = "toggle", toggled
				selected.Ranges = nil
			} else {
				selected.Mode = "ranges"
			}
		}
	}
	p.report.Selection, p.report.HasSelection = selected, true
}

// Row identity is fixed for this list binding. ReleaseScenes clears the list
// (including this closure) along with the pane's other references.
func (p *pane) bindRowKeys(frame historyview.Snapshot) {
	p.list.Key = func(i int) any { return frame.OID(i) }
}

func (p *pane) table(c *ui.Context, v historyview.Values, width float32, focused bool) {
	p.bindRowKeys(p.frame)
	// Deferred table callbacks borrow the mounted snapshot. Check the
	// captured target before consulting it so a retired event cannot pick
	// the same row number from a different list.
	frame := &p.frame
	current := func() bool {
		return p.scene == v.Scene && p.values.Token == v.Token && p.projection == v.Projection &&
			p.rows == v.Reading.Rows && p.comparisonView == v.ComparisonView
	}
	columns := []ui.TableColumn{{ID: "graph", Title: frame.Text("分支图"), Width: min(float32(160), max(float32(60), historyview.GraphCanvasWidth(v.Lanes, v.GraphLaneSpacing)))}, {ID: "subject", Title: frame.Text("提交")}}
	keys := []string{"graph", "subject"}
	if width >= 700 {
		columns = append(columns, ui.TableColumn{ID: "author", Title: frame.Text("作者"), Width: 105})
		keys = append(keys, "author")
	}
	columns = append(columns, ui.TableColumn{ID: "date", Title: frame.Text("日期"), Width: 85})
	keys = append(keys, "date")
	if width >= 900 {
		columns = append(columns, ui.TableColumn{ID: "id", Title: "ID", Width: v.HashWidth})
		keys = append(keys, "id")
	}
	p.list.HeaderCell = func(header ui.Element, index int) {
		column := columns[index]
		label := fmt.Sprintf(frame.Text("调整「%s」列宽"), column.Title)
		if column.ID == "graph" {
			label = frame.Text("调整分支图列宽")
		}
		p.columnResize.Measure(header, column, label)
	}
	p.list.CellMenu = func(menu *ui.Menu, row, col int) {
		if !current() || row < 0 || row >= frame.Count() || col < 0 || col >= len(keys) {
			return
		}
		p.nativeMenu(menu, historycommand.MenuRequest{Row: frame.OID(row), Column: keys[col]}, true)
	}

	lastIndex := -1
	var row historyview.Row
	var table ui.Element
	viewui.ListTypeface(c, v.NoRowHover, frame.Style().Font, frame.Style().FontSize).Fill().Children(func() {
		table = ui.Table(c.Key(v.TargetKey), &p.list, columns, frame.Count(), func(index, col int) {
			if !current() || index < 0 || index >= frame.Count() {
				return
			}
			if col == 0 {
				p.anchor.TableRow(c, index)
			}
			if lastIndex != index {
				row = frame.Row(index)
				lastIndex = index
			}
			opacity := float32(1)
			if row.Dimmed {
				opacity = .48
			}
			meta := c.Theme().TextMuted
			if p.selected.Has(row.OID) && p.list.Focused(c) {
				meta = c.Theme().AccentText
			}
			switch keys[col] {
			case "graph":
				p.graphCell(c, row, index, v.Lanes, v.GraphLaneSpacing)
			case "subject":
				ui.Column(c).FillWidth().MinWidth(0).Children(func() {
					line := ui.Row(c).Opacity(opacity).Height(max(18, frame.Style().FontSize+4)).FillWidth().Gap(5).AlignItems(ui.Center)
					cellWidth := line.Bounds().W
					if cellWidth <= 0 {
						cellWidth = max(100, width-350)
					}
					line.Children(func() {
						side := ""
						if row.OID != "" && row.OID == v.ComparisonOld {
							side = v.OldLabel
						} else if row.OID != "" && row.OID == v.ComparisonNew {
							side = v.NewLabel
						}
						if row.OID != "" && row.OID == v.HiddenOwner {
							side = frame.Text("含当前选择")
						}
						if side == "" && row.ComparisonSide != "" {
							ui.Text(c, row.ComparisonSide).FontSize(10).TextColor(meta).Width(40).SingleLine().Shrink(0).PassThrough()
							cellWidth -= 45
						}
						if side != "" {
							tag := ui.Text(c, side).Bold().FontSize(10).Padding(1, 4).Radius(3).Border(1, c.Theme().Border).Shrink(0).PassThrough()

							w, _ := c.MeasureText(0, ui.Span{Text: side, Size: 10, Weight: 600})
							if v.ComparisonOpen {
								pad := max(0, 30-w)
								tag.Margin(0, pad, 0, 0)
								cellWidth -= pad
							}
							cellWidth -= w + 15
						}
						if row.OID == v.FindTarget {
							ui.Box(c.Key("current-match")).Width(3).Height(14).Shrink(0).Radius(1).Background(c.Theme().Focus).PassThrough()
						}
						title, matches := row.Subject, row.SubjectMatches
						if row.IndirectMatch {
							ui.Text(c, v.LocateHint).FontSize(10).TextColor(frame.Style().Highlight).Background(frame.Style().HighlightBackground).Padding(1, 3).Radius(3).SingleLine().Shrink(0).PassThrough()
						}
						if width < 900 && len(row.HashMatches) > 0 {
							ui.Text(c, "ID").FontSize(10).TextColor(frame.Style().Highlight).Background(frame.Style().HighlightBackground).Tooltip(row.OID)
						}
						if width < 700 && len(row.CommitterMatches) > 0 {
							ui.Text(c, frame.Text("提交者")).FontSize(10).TextColor(frame.Style().Highlight).Background(frame.Style().HighlightBackground).Tooltip(row.Committer)
						}
						if width < 700 && len(row.AuthorMatches) > 0 {
							ui.Text(c, frame.Text("作者")).FontSize(10).TextColor(frame.Style().Highlight).Background(frame.Style().HighlightBackground).Tooltip(row.AuthorTooltip)
						}
						if len(matches) > 0 && matches[0].Start > 0 {
							m := matches[0]
							if w, _ := c.MeasureText(0, ui.Span{Text: title[:m.End], Size: frame.Style().FontSize}); w > cellWidth-24 {
								title = "…" + title[m.Start:]
								matches = []historyview.TextRange{{Start: len("…"), End: len("…") + m.End - m.Start}}
							}
						}
						anchor := ui.RichText(c, historySpans(title, matches, frame.Style().HighlightBackground, frame.Style().Highlight)...).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Description(row.MessageTooltip + "\n" + row.Author + " · " + row.OID)
						anchor.PassThrough()
						p.hover(c, anchor, row, nil)
						p.badges(c, row, title, cellWidth)
						ui.Box(c).Grow(1)
					})
					if row.BodyMatch && row.FindPreview != "" {
						ui.RichText(c, historySpans(row.FindPreview, row.FindPreviewMatches, frame.Style().HighlightBackground, frame.Style().Highlight)...).FontSize(11).TextColor(meta).SingleLine().Ellipsis("…").FillWidth().Description(frame.Text("正文命中")).PassThrough()
					}
				})
			case "author":
				ui.Column(c).FillWidth().MinWidth(0).Children(func() {
					ui.RichText(c, historySpans(row.Author, row.AuthorMatches, frame.Style().HighlightBackground, frame.Style().Highlight)...).Opacity(opacity).TextColor(meta).SingleLine().Tooltip(row.AuthorTooltip)
					if len(row.CommitterMatches) > 0 {
						ui.RichText(c, historySpans(row.Committer, row.CommitterMatches, frame.Style().HighlightBackground, frame.Style().Highlight)...).FontSize(11).SingleLine().Ellipsis("…").TextColor(meta).Tooltip(frame.Text("提交者") + " · " + row.Committer)
					}
				})
			case "date":
				viewui.Typeface(ui.RichText(c, historySpans(row.Date, row.DateMatches, frame.Style().HighlightBackground, frame.Style().Highlight)...).TextColor(meta).Opacity(opacity).FontSize(11), frame.Style().Font, frame.Style().FontSize).Tooltip(row.DateTooltip)
			case "id":
				viewui.Typeface(ui.RichText(c, historySpans(row.Hash, row.HashMatches, frame.Style().HighlightBackground, frame.Style().Highlight)...).TextColor(meta).Opacity(opacity).Font("monospace").FontSize(11), frame.Style().Font, frame.Style().FontSize).SingleLine().Ellipsis("…").Tooltip(row.OID)
			}
		}).Grow(1).FillWidth().Label(frame.Text("历史列表"))
		if !p.showColumns {
			table.Margin(-(c.Theme().Space(8) + 1), 0, 0, 0)
		}
	})

	p.anchor.TrackTable(c, &p.list, table)
	if focused {
		table.Focus()
	}
	table.PointerPosition()
	table.HandleInput(func(event ui.InputEvent) bool {
		if event.Kind != ui.InputCommand || event.Text != "selectAll" || !current() {
			return false
		}
		if v.ComparisonView != "" {
			return true
		}
		p.selected.Clear()
		for i := 0; i < frame.Count(); i++ {
			p.selected.Add(frame.OID(i))
		}
		p.selection("all")
		p.report.Selection.Source = "menu"
		p.sendSelection()
		return true
	})
	table.OnShortcut(0, ui.KeyLeft, func() {
		if current() && v.ComparisonView == "" && p.selectedRow >= 0 && p.selectedRow < frame.Count() {
			p.action(v, historyview.Fold, "", "", "", frame.OID(p.selectedRow), "shortcut", true)
		}
	})
	table.OnShortcut(0, ui.KeyRight, func() {
		if current() && v.ComparisonView == "" && p.selectedRow >= 0 && p.selectedRow < frame.Count() {
			p.action(v, historyview.Fold, "", "", "", frame.OID(p.selectedRow), "shortcut", false)
		}
	})
	if v.ComparisonView == "" && table.Changed() && !p.report.SelectionSubmitted && p.nativeSelectionChanged() {
		p.submitSelection()
	}
	if (table.Submitted() || v.ComparisonView != "" && table.Changed()) && p.selectedRow >= 0 && p.selectedRow < frame.Count() {
		p.action(v, historyview.Button, "history-submit", "", "", frame.OID(p.selectedRow), "button", false)
	}
}

// table verifies the scene, token, rows and comparison before calling.
// Button reports use that mounted frame. Painting keeps only the geometry.
func (p *pane) graphCell(c *ui.Context, row historyview.Row, index, lanes, spacing int) {
	height := max(float32(24), p.frame.Style().FontSize+10)
	if row.BodyMatch || len(row.CommitterMatches) > 0 {
		height += 15
	}
	cell := ui.Box(c.Key(row.Key + ":graph")).Height(height).MarginY(-3).FillWidth().Clip()
	if cell.Bounds().W > 0 {
		p.graphViewport = cell.Bounds().W
		p.graphWindowX = cell.Bounds().X
	}
	maxScroll := max(float32(0), historyview.GraphCanvasWidth(lanes, spacing)-p.graphViewport)
	p.graphScroll.X = min(p.graphScroll.X, maxScroll)
	cell.HandleInput(func(event ui.InputEvent) bool {
		dx := event.DX
		if event.Mods&ui.Shift != 0 && dx == 0 {
			dx = event.DY
		}
		if event.Kind == ui.InputScroll && dx != 0 {
			p.graphScroll.X = min(max(float32(0), p.graphScroll.X+dx), maxScroll)
			return true
		}
		return false // Vertical wheel stays with the history list.
	})
	offset := p.graphScroll.X
	mx, my, over := cell.PointerPosition()
	xpoint := historyview.GraphLaneX(row.Lane, spacing) - offset
	hit := over && (mx-xpoint)*(mx-xpoint)+(my-12)*(my-12) <= 49
	foldHit := over && mx >= xpoint+8 && mx <= xpoint+17 && my >= 5 && my <= 19
	// Painting can outlive table construction. Capture only this cell's
	// immutable geometry and style, never the whole history view.
	nodeLane, laneColor, edges := row.Lane, row.Color, row.Edges
	focusActive, focused := row.FocusActive, row.Focused
	head, boundary, canFold, hidden := row.Head, row.Boundary, row.CanFold, row.Hidden > 0
	// The table clips at the padded column, outside this inner box.
	// Include its horizontal inset and room for the stroke and antialiasing.
	margin := c.Theme().Space(2.5) + 4
	cell.Draw(func(painter *ui.Painter, r ui.Rect) {
		x := func(lane int) float32 {
			return r.X + historyview.GraphLaneX(lane, spacing) - offset
		}
		// StrokePath consumes the command list synchronously. Reuse its
		// storage within this paint only, including for wide merges.
		var path ui.Path
		for _, edge := range edges {
			x0, x1 := x(edge.From), x(edge.To)
			// Keep lines crossing the viewport even if both ends are outside.
			if max(x0, x1) < r.X-margin || min(x0, x1) > r.X+r.W+margin {
				continue
			}
			path.Reset()
			path.MoveTo(x0, r.Y+r.H*edge.Start)
			path.LineTo(x1, r.Y+r.H*edge.End)
			color, width := edge.Color, float32(1.5)
			if focusActive && !edge.Focused {
				color.A = 90
			}
			painter.StrokePath(&path, width, color)
		}
		cx, cy := x(nodeLane), r.Y+r.H/2
		nodeColor := laneColor
		if focusActive && !focused {
			nodeColor.A = 90
		}
		painter.Fill(ui.Rect{X: cx - 4, Y: cy - 4, W: 8, H: 8}, nodeColor, 4)
		painter.Stroke(ui.Rect{X: cx - 4, Y: cy - 4, W: 8, H: 8}, c.Theme().Background, 4, 1)
		if head {
			painter.Stroke(ui.Rect{X: cx - 6, Y: cy - 6, W: 12, H: 12}, laneColor, 6, 1)
		}
		if canFold || hidden {
			fx := cx + 12
			painter.Line(fx-3, cy, fx+3, cy, 1.5, c.Theme().Text)
			if hidden {
				painter.Line(fx, cy-3, fx, cy+3, 1.5, c.Theme().Text)
			}
		}
		if boundary {
			painter.Fill(ui.Rect{X: cx - 1, Y: r.Y + r.H - 3, W: 2, H: 2}, c.Theme().TextMuted, 1)
		}
	})
	cell.Children(func() {
		b := ui.ButtonBase(c.Key(row.Key+":select")).Absolute().Left(xpoint-7).Top(5).Size(14, 14).Label(p.frame.Text("提交") + " · " + row.Hash).Tooltip(row.GraphTooltip)
		if b.Clicked() {
			if p.comparisonView != "" {
				p.action(p.values, historyview.Button, "history-submit", "", "", row.OID, "button", false)
				return
			}
			p.selectedRow = index
			p.selected.Clear()
			p.selected.Add(row.OID)
			p.selection("replace")
			p.report.Selection.Target = row.OID
			p.sendSelection()
		}
	})
	if row.CanFold || row.Folded {
		cell.Children(func() {
			b := ui.ButtonBase(c.Key(row.Key+":fold")).Absolute().Left(xpoint+8).Top(4).Size(10, 16).Label(p.frame.Text("点击折叠支线") + " · " + row.Hash)
			if b.Clicked() {
				p.action(p.values, historyview.Fold, "", "", "", row.OID, "button", !row.Folded)
			}
		})
	}
	if hit {
		cell.Tooltip(row.GraphTooltip)
	}
	if foldHit && (row.CanFold || row.Hidden > 0) {
		tip := p.frame.Text("点击折叠支线")
		if row.Hidden > 0 {
			tip = fmt.Sprintf(p.frame.Text("已折叠 %d 条 · 点击展开"), row.Hidden)
		}
		cell.Tooltip(tip)
	}
}

func (p *pane) nativeSelectionChanged() bool {
	v := p.values
	if p.selected.Len() != len(v.Selected) {
		return true
	}
	for _, id := range v.Selected {
		if !p.selected.Has(id) {
			return true
		}
	}
	return p.selectedRow != p.boundRow
}
func (p *pane) submitSelection() { p.selection(""); p.sendSelection() }
func (p *pane) sendSelection() {
	if p.report.SelectionSubmitted {
		return
	}
	outcome := p.commands.Select(p.report.Selection)
	p.report.SelectionResult = outcome
	p.report.SelectionSubmitted = true
	p.resetSelection = !outcome.Accepted
	if outcome.Error != "" {
		p.report.CommandError = outcome.Error
	}
}
func renderHistoryMenu(menu *ui.Menu, items []historyview.MenuItem, showColumns bool) historyview.MenuItem {
	var chosen historyview.MenuItem
	for _, item := range items {
		if item.Separator {
			menu.Separator()
			continue
		}
		if len(item.Children) > 0 {
			menu.Submenu(item.Label, func(child *ui.Menu) {
				if entry := renderHistoryMenu(child, item.Children, showColumns); entry.Key != "" {
					chosen = entry
				}
			})
			continue
		}
		checked := item.Checked || item.Key == historyview.HistoryColumnsMenuKey && showColumns
		if menu.Item(item.Label).Disabled(item.Disabled).Checked(checked).Chosen() {
			chosen = item
		}
	}
	return chosen
}

func (p *pane) nativeMenu(menu *ui.Menu, request historycommand.MenuRequest, selectRow bool) {
	if p.values.ComparisonView == "" && selectRow && !p.report.SelectionSubmitted && p.nativeSelectionChanged() {
		p.submitSelection()
	}
	fresh := p.commands.Menu(request)
	values := fresh.Values()
	chosen := renderHistoryMenu(menu, values.Items, p.showColumns)
	if chosen.Key != "" {
		original := p.menu.Values()
		switch chosen.Key {
		case historyview.HistoryColumnsMenuKey:
			if original.Scope != "" {
				p.showColumns = !p.showColumns
			}
		case historyview.GraphSpacingInputKey:
			if original.Scope != "" {
				p.spacingScope, p.spacingText = original.Scope, chosen.InputValue
				p.spacingCommands, p.spacingFocus, p.spacingError = p.menuCommands, true, ""
			}
		default:
			result := p.menuCommands.Choose(historycommand.MenuChoice{Scope: original.Scope, Key: chosen.Key, Reading: p.reading(), GraphViewport: p.graphViewport})
			p.report.MenuExecuted = true
			p.report.MenuResult = result
			p.report.CommandError = result.Error
		}
		p.menu, p.menuCommands = historyview.MenuSnapshot{}, historycommand.Client{}
	} else {
		p.menu, p.menuCommands = fresh, p.commands
		if values.Error != "" {
			p.report.CommandError = values.Error
		}
	}
}
