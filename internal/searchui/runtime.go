// Package searchui owns Search native components and provisional gestures.
package searchui

import "xggit/internal/stdwidgets"

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"xggit/internal/searchcommand"
	"xggit/internal/searchview"
	"xggit/internal/viewui"
)

type Action struct {
	Scene, DocumentID, Token, Kind, Key, Name, Value, Source string
	Enabled                                                  bool
}
type Input struct {
	Key     string
	Element ui.Element
}
type Report struct {
	Scene, DocumentID, ContextID                        string
	Version, DeliveryConsumed                           uint64
	Position                                            stdwidgets.ListPosition
	ContextX, ContextY                                  float32
	Ready, ContextReady, ResultsFocused, ContextFocused bool
	Inputs                                              []Input
	Actions                                             []Action
	HasColumns, HasSplit                                bool
	Order                                               []string
	Widths                                              []searchview.ColumnWidth
	Split                                               float32
	Error                                               string
}
type native struct {
	contextWidth, contextHeight                       float32
	matchVisible                                      bool
	revealContext                                     bool
	frame                                             searchview.Snapshot
	commands, menuCommands                            searchcommand.Client
	opening                                           searchview.MenuSnapshot
	list                                              ui.ListState
	selected                                          ui.Selection[int]
	cursor                                            int
	scene, document, selectionToken, contextID        string
	readingVersion, deliveryPending, deliveryConsumed uint64
	contextScroll                                     ui.ScrollState
	contextElement                                    ui.Element
	split                                             float32
	splitPending, forceRestore, selectionSubmitted    bool
	composing                                         map[string]bool
	submitKey                                         string
	submitPending                                     bool
	report                                            Report
}
type Runtime struct{ panes map[string]*native }
type Source struct {
	runtime *Runtime
	scene   string
}

func New() *Runtime                           { return &Runtime{panes: map[string]*native{}} }
func (r *Runtime) Source(scene string) Source { return Source{r, scene} }
func (s Source) Read() (Report, bool) {
	if s.runtime == nil {
		return Report{}, false
	}
	return s.runtime.Reading(s.scene)
}
func (r *Runtime) ReleaseScenes(live []string) {
	for scene := range r.panes {
		if !slices.Contains(live, scene) {
			delete(r.panes, scene)
		}
	}
}
func (r *Runtime) Reading(scene string) (Report, bool) {
	p := r.panes[scene]
	if p == nil {
		return Report{}, false
	}
	v := p.frame.Values()
	return Report{Scene: p.scene, DocumentID: p.document, ContextID: p.contextID, Version: p.readingVersion, DeliveryConsumed: p.deliveryConsumed, Position: stdwidgets.SnapshotPosition(&p.list), ContextX: p.contextScroll.X, ContextY: p.contextScroll.Y, Ready: v.Ready, ContextReady: v.ContextReady, ResultsFocused: p.report.ResultsFocused, ContextFocused: p.report.ContextFocused}, true
}
func (r *Runtime) Focus(c *ui.Context, scene, region string) bool {
	p := r.panes[scene]
	if p == nil {
		return false
	}
	switch region {
	case "results":
		return p.list.Focus(c)
	case "context":
		if p.contextElement.Valid() {
			p.contextElement.Focus()
			return true
		}
	}
	return false
}
func (r *Runtime) Focused(c *ui.Context, scene, region string) bool {
	p := r.panes[scene]
	if p == nil {
		return false
	}
	switch region {
	case "results":
		return p.list.Focused(c)
	case "context":
		return p.contextElement.Valid() && p.contextElement.Focused()
	}
	return false
}
func (r *Runtime) FocusWithin(c *ui.Context, scene, region string) bool {
	p := r.panes[scene]
	if p == nil {
		return false
	}
	switch region {
	case "results":
		return p.list.FocusWithin(c)
	case "context":
		return p.contextElement.Valid() && p.contextElement.FocusWithin()
	}
	return false
}
func (r *Runtime) Reject(scene string) {
	if p := r.panes[scene]; p != nil {
		p.forceRestore = true
	}
}
func (p *native) mount(frame searchview.Snapshot, commands searchcommand.Client) string {
	v, reading := frame.Values(), frame.Reading()
	document := frame.Document().Values().ID
	if v.Scene == "" || document == "" {
		return "Search缺少原页面/结果身份"
	}
	fresh := p.scene != v.Scene || p.document != document
	if fresh {
		p.list = ui.ListState{}
		p.selected.Clear()
		p.deliveryConsumed = 0
		p.opening = searchview.MenuSnapshot{}
		p.menuCommands = searchcommand.Client{}
	}
	if fresh || p.forceRestore || p.frame.Reading().LayoutVersion != reading.LayoutVersion {
		p.list.Columns = ui.TableLayout{Order: slices.Clone(reading.Order), Widths: map[string]float32{}}
		for _, w := range reading.Widths {
			p.list.Columns.Widths[w.ID] = w.Width
		}
		p.split = reading.Split
		if p.split == 0 {
			p.split = 60
		}
		p.splitPending = false
	}
	if fresh || p.forceRestore || p.readingVersion != reading.Version {
		stdwidgets.RestorePosition(&p.list, reading.Position)
		p.deliveryPending = 0
		if v.Delivery.Version != 0 && v.Delivery.Version == reading.Version && v.Delivery.Row >= 0 && v.Delivery.Row < frame.Document().Len() {
			p.list.ScrollTo(v.Delivery.Row, ui.Center)
			p.deliveryPending = v.Delivery.Version
		}
	}
	if fresh || p.forceRestore || p.readingVersion != reading.Version || p.selectionToken != v.SelectionToken {
		p.selected.Clear()
		for _, index := range frame.Selected() {
			p.selected.Add(index)
		}
		p.cursor = v.SelectedRow
	}
	if fresh || p.forceRestore || p.readingVersion != reading.Version || p.contextID != v.ContextID {
		p.matchVisible = false
		p.revealContext = v.ContextReady && v.ContextID != "" && (fresh || p.contextID != v.ContextID) && reading.ContextX == 0 && reading.ContextY == 0
		p.contextScroll = ui.ScrollState{X: reading.ContextX, Y: reading.ContextY}
	}
	p.scene, p.document, p.selectionToken, p.contextID = v.Scene, document, v.SelectionToken, v.ContextID
	p.readingVersion, p.frame, p.commands = reading.Version, frame, commands
	p.forceRestore, p.selectionSubmitted = false, false
	p.list.Selected, p.list.Selection = &p.cursor, &p.selected
	p.report = Report{}
	return ""
}
func (p *native) action(kind, key, name, value, source string, enabled bool) {
	v := p.frame.Values()
	p.report.Actions = append(p.report.Actions, Action{Scene: p.scene, DocumentID: p.document, Token: v.Token, Kind: kind, Key: key, Name: name, Value: value, Source: source, Enabled: enabled})
}
func (p *native) selectionDirty() bool {
	v := p.frame.Values()
	if p.cursor != v.SelectedRow || p.selected.Len() != len(p.frame.Selected()) {
		return true
	}
	for _, row := range p.frame.Selected() {
		if !p.selected.Has(row) {
			return true
		}
	}
	return false
}
func (p *native) selection(mode, source string) searchview.Selection {
	frame := p.frame
	v := frame.Values()
	before := map[int]bool{}
	for _, i := range frame.Selected() {
		before[i] = true
	}
	intent := searchview.Selection{Projection: p.document, Base: v.SelectionToken, Mode: mode, Cursor: p.cursor + 1, Source: source}
	if mode != "" {
		return intent
	}
	if p.selected.Len() == 0 {
		intent.Mode = "clear"
		return intent
	}
	all, changed, toggle := true, 0, -1
	for i := 0; i < frame.Document().Len(); {
		on, first, last := p.selected.Has(i), -1, -1
		for i < frame.Document().Len() && p.selected.Has(i) == on {
			if before[i] != on {
				changed++
				toggle = i
				if first < 0 {
					first = i
				}
				last = i
			}
			i++
		}
		if !on {
			all = false
		}
		if first >= 0 {
			op := "remove"
			if on {
				op = "add"
			}
			intent.Ranges = append(intent.Ranges, searchview.Range{First: first + 1, Last: last + 1, Operation: op})
		}
	}
	switch {
	case all:
		intent.Mode = "all"
		intent.Ranges = nil
	case changed == 1:
		intent.Mode = "toggle"
		intent.Ranges = nil
		row, _ := frame.Document().Row(toggle)
		intent.Path, intent.Line = row.Path, row.Line
	default:
		intent.Mode = "ranges"
		if changed == 0 {
			op := "remove"
			if before[0] {
				op = "add"
			}
			intent.Ranges = []searchview.Range{{First: 1, Last: 1, Operation: op}}
		}
	}
	return intent
}
func (p *native) submitSelection(mode, source string) {
	if p.frame.Values().Disabled || p.frame.Values().Loading {
		return
	}
	result := p.commands.Select(p.selection(mode, source))
	p.selectionSubmitted = true
	if result.Error != "" {
		p.report.Error = result.Error
	}
	if !result.Accepted {
		p.forceRestore = true
		p.report.Error = result.Error
	}
}
func renderMenu(m *ui.Menu, items []searchview.MenuItem) string {
	chosen := ""
	for _, item := range items {
		if item.Separator {
			m.Separator()
			continue
		}
		if len(item.Children) > 0 {
			m.Submenu(item.Label, func(child *ui.Menu) {
				if key := renderMenu(child, item.Children); key != "" {
					chosen = key
				}
			})
			continue
		}
		if m.Item(item.Label).Disabled(item.Disabled).Chosen() {
			chosen = item.Key
		}
	}
	return chosen
}
func (p *native) menu(m *ui.Menu) {
	if !p.selectionSubmitted && p.selectionDirty() {
		p.submitSelection("", "menu")
	}
	fresh := p.commands.Menu()
	chosen := renderMenu(m, fresh.Items())
	if chosen == "" {
		p.opening, p.menuCommands = fresh, p.commands
		if fresh.Error() != "" {
			p.report.Error = fresh.Error()
		}
		return
	}
	result := p.menuCommands.Choose(searchcommand.MenuChoice{Scope: p.opening.Scope(), Key: chosen})
	if result.Error != "" {
		p.report.Error = result.Error
	}
	p.opening, p.menuCommands = searchview.MenuSnapshot{}, searchcommand.Client{}
}
func (p *native) context(c *ui.Context) {
	v := p.frame.Values()
	p.contextElement = ui.Element{}
	ui.Column(c).Fill().Children(func() {
		if v.ContextTitle == "" {
			return
		}
		ui.Row(c).FillWidth().Padding(5, 8).Gap(6).Label(v.ContextTitle).Tooltip(v.ContextTitle).Children(func() {
			slot := ui.Row(c).Grow(1).MinWidth(0)
			slot.Children(func() {
				label := v.ContextPath
				if label == "" {
					label = v.ContextTitle
				} else if v.ContextHint != "" {
					label = viewui.FileLabel(c, label, v.ContextHint, slot.Bounds().W, 11, "")
				} else {
					label = viewui.MiddleFit(c, label, slot.Bounds().W, 11)
				}
				ui.Text(c, label).FontSize(11).SingleLine().Ellipsis("…").TextColor(c.Theme().TextMuted)
			})
			if v.ContextPath != "" {
				ui.Text(c, fmt.Sprintf("L%d", v.ContextLine)).Font("monospace").FontSize(11).Shrink(0)
			}
		})
		if v.ContextError != "" {
			ui.Text(c, v.ContextError).SingleLine().Ellipsis("…").FillWidth().TextColor(c.Theme().Danger).Padding(5)
		}
		style := p.frame.Style()
		makeScroll := ui.Scroll
		if !style.WrapContext {
			makeScroll = ui.ScrollBoth
		}
		scroll := makeScroll(c.Key("search-context")).TrackScroll(&p.contextScroll).Grow(1).FillWidth().Focusable().Label(p.frame.Text("context"))
		p.contextElement = scroll
		scroll.Children(func() {
			lines := ui.Column(c).Padding(4, 8, 4, 0)
			if style.WrapContext {
				lines.FillWidth().MinWidth(0)
			}
			lines.Children(func() {
				for _, row := range p.frame.Context() {
					line := ui.Row(c).Gap(0)
					if style.WrapContext {
						line.FillWidth().MinWidth(0).AlignItems(ui.Start)
					}
					line.Children(func() {
						number := ui.Text(c, fmt.Sprint(row.Line)).Width(60).Padding(0, 10, 0, 0).TextAlign(ui.End).TextColor(c.Theme().TextMuted).Font("monospace")
						if !style.WrapContext && p.contextScroll.X > 0 {
							number.Translate(p.contextScroll.X, 0).ZIndex(1).Background(c.Theme().Background)
						}
						if row.Line == v.ContextLine {
							if !style.WrapContext && p.contextScroll.X > 0 {
								number.Background(c.Theme().SurfaceHover)
							}
							number.Bold().TextColor(c.Theme().Text)
							line.Background(c.Theme().SurfaceHover)
						}
						parts := spans(row.Text, row.Ranges, style)
						code := ui.RichText(c, parts...).Font(style.ContextFont).FontSize(style.ContextFontSize)
						if row.Line == v.ContextLine && v.ContextReady {
							bounds := scroll.Bounds()
							resize := bounds.W != p.contextWidth || bounds.H != p.contextHeight
							reveal := p.revealContext || resize && p.matchVisible
							p.contextWidth, p.contextHeight = bounds.W, bounds.H
							p.revealContext = false
							// A non-interactive marker lets the viewport reveal just the
							// matched text, even if the row spans several screen widths.
							target := line
							if len(row.Ranges) > 0 {
								x, y := float32(60), float32(0)
								for _, part := range parts {
									part.Font, part.Size = style.ContextFont, style.ContextFontSize
									w, h := c.MeasureText(0, part)
									if part.Weight == 600 {
										if style.WrapContext {
											x = 60
											w = 1
										}
										target = ui.Box(c).Absolute().Left(x).Top(y).Width(max(1, w) + 5).Height(max(1, h)).PassThrough()
										break
									}
									if style.WrapContext && bounds.W > 68 {
										_, height := c.MeasureText(bounds.W-68, part)
										y = max(0, height-h)
									}
									x += w
								}
							}
							box := target.Bounds()
							p.matchVisible = box.W > 0 && box.Y+box.H > bounds.Y && box.Y < bounds.Y+bounds.H && box.X+box.W > bounds.X && box.X < bounds.X+bounds.W
							if reveal {
								target.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter})
							}
						}
						if style.WrapContext {
							code.Grow(1).Shrink(1).MinWidth(0)
						} else {
							code.SingleLine()
						}
					})
				}
			})
		})
	})
}
func (r *Runtime) Render(c *ui.Context, frame searchview.Snapshot, commands searchcommand.Client) Report {
	v := frame.Values()
	p := r.panes[v.Scene]
	if p == nil {
		p = &native{}
		r.panes[v.Scene] = p
	}
	if failure := p.mount(frame, commands); failure != "" {
		return Report{Error: failure}
	}
	c = c.Key(v.Scene)
	area := ui.Column(c).Fill()
	area.Children(func() {
		p.toolbar(c, area.Bounds().W)
		c := c.Key(p.document)
		if v.Error != "" {
			ui.Row(c).Padding(3, 7).Gap(5).Children(func() {
				ui.Text(c, v.Error).TextColor(c.Theme().Danger).SingleLine().Ellipsis("…").Grow(1).MinWidth(0).Tooltip(v.ErrorDetail)
				p.control(c, "retry", v.Retry)
			})
		}
		if v.FileError != "" {
			ui.Text(c, v.FileError).TextColor(c.Theme().Danger).SingleLine().Ellipsis("…").Padding(5)
		}
		if v.Applied != "" {
			ui.Text(c, v.Applied).FontSize(11).TextColor(c.Theme().TextMuted).Padding(3, 7).SingleLine().Ellipsis("…").Tooltip(v.Applied)
		}
		if v.EmptyTitle != "" {
			p.contextElement = ui.Element{}
			p.splitPending = false
			ui.Column(c).Fill().Center().Gap(7).Padding(14).Children(func() {
				ui.Text(c, v.EmptyTitle).Bold().SingleLine().Ellipsis("…").Tooltip(v.EmptyTitle)
				ui.Text(c, frame.Text("empty-help")).TextColor(c.Theme().TextMuted).FontSize(11)
				ui.Row(c).Gap(8).Children(func() {
					if ui.Button(c.Key("edit-search"), frame.Text("edit-search")).Disabled(v.Disabled).Clicked() {
						p.action("control", v.EmptyFocusKey, "", "", "button", false)
					}
					if ui.Button(c.Key("open-records"), frame.Text("open-records")).Disabled(v.Disabled).Clicked() {
						p.action("records", "", "", "", "button", true)
					}
				})
			})
		} else if v.DetailsHidden {
			ui.Column(c.Key("search-list-only")).Grow(1).FillWidth().MinHeight(0).Children(func() { p.table(c) })
			p.splitPending = false
		} else {
			split := ui.SplitVerticalPercent(c, &p.split, func() { p.table(c) }, func() { p.context(c) }).Grow(1).FillWidth().Label("layout-resize/search-results")
			if split.Changed() {
				p.splitPending = true
			}
			if !stdwidgets.PointerHeld(c) && p.splitPending {
				p.report.HasSplit = true
				p.report.Split = min(float32(90), max(float32(10), p.split))
				p.splitPending = false
			}
		}
		if area.Bounds().W < 820 && v.EmptyTitle == "" {
			ui.Row(c).Padding(5).Gap(10).Children(func() {
				ui.Text(c, fmt.Sprintf(frame.Text("counts"), v.Files, frame.Document().Len())).FontSize(11).TextColor(c.Theme().TextMuted)
				if v.Selection != "" {
					ui.Text(c, v.Selection).FontSize(11).Bold()
				}
			})
		}
	})
	if p.submitPending {
		p.action("submit", "", "query", p.submitKey, "button", false)
		p.submitKey = ""
		p.submitPending = false
	}
	if p.deliveryPending != 0 {
		c.Invalidate()
	}
	p.report.ResultsFocused = p.list.Focused(c)
	p.report.ContextFocused = p.contextElement.Valid() && p.contextElement.Focused()
	pose, _ := r.Reading(v.Scene)
	pose.Inputs, pose.Actions, pose.Error = p.report.Inputs, p.report.Actions, p.report.Error
	pose.HasSplit, pose.Split = p.report.HasSplit, p.report.Split
	reading := frame.Reading()
	order := slices.Clone(p.list.Columns.Order)
	widths := []searchview.ColumnWidth{}
	for id, w := range p.list.Columns.Widths {
		widths = append(widths, searchview.ColumnWidth{ID: id, Width: w})
	}
	slices.SortFunc(widths, func(a, b searchview.ColumnWidth) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	if !stdwidgets.PointerHeld(c) && (!slices.Equal(order, reading.Order) || !slices.Equal(widths, reading.Widths)) {
		pose.HasColumns = true
		pose.Order, pose.Widths = order, widths
	}
	return pose
}
func (p *native) table(c *ui.Context) {
	frame := p.frame
	v := frame.Values()
	document := frame.Document()
	style := frame.Style()
	p.list.Key = func(index int) any { return index }
	p.list.CellMenu = func(m *ui.Menu, row, col int) { p.menu(m) }
	area := viewui.ListHover(c, v.NoRowHover).Fill()
	width := area.Bounds().W
	pathWidth, lineWidth := resultWidths(width)
	columns := []ui.TableColumn{{ID: "path", Title: frame.Text("file"), Width: pathWidth}, {ID: "line", Title: frame.Text("line"), Width: lineWidth, Align: ui.End}, {ID: "text", Title: frame.Text("text")}}
	var table ui.Element
	area.Children(func() {
		table = ui.Table(c, &p.list, columns, document.Len(), func(index, column int) {
			row, _ := document.Row(index)
			switch column {
			case 0:
				if row.Hint == "" {
					viewui.MiddleText(c, row.Path, c.Theme().FontSize).PassThrough()
				} else {
					slot := ui.Row(c).FillWidth().MinWidth(0).Clip().PassThrough()
					slot.Children(func() {
						label := viewui.FileLabel(c, row.Path, row.Hint, slot.Bounds().W, c.Theme().FontSize, "")
						ui.Text(c, label).SingleLine().Ellipsis("…").Tooltip(row.Path).Description(row.Path).PassThrough()
					})
				}
			case 1:
				ui.Text(c, fmt.Sprint(row.Line))
			case 2:
				cell := ui.Row(c).FillWidth().MinWidth(0).Clip().PassThrough()
				cell.Children(func() {
					parts := resultSpans(row, style, cell.Bounds().W)
					ui.RichText(c, parts...).SingleLine().Ellipsis("…").MinWidth(0).FillWidth().Font("monospace").Description(row.Text).Tooltip(row.Text).PassThrough()
				})
			}
		}).Fill().Label(frame.Text("results")).DrawOver(func(_ *ui.Painter, _ ui.Rect) {
			if p.document == document.Values().ID && p.readingVersion == frame.Reading().Version && p.deliveryPending == v.Delivery.Version && v.Delivery.Version != 0 {
				p.deliveryConsumed = p.deliveryPending
				p.deliveryPending = 0
			}
		})
	})

	if v.Disabled || v.Loading && !v.Ready {
		table.Disabled(true)
	}
	table.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind != ui.InputCommand || ev.Text != "selectAll" {
			return false
		}
		p.submitSelection("all", "menu")
		return true
	})
	if table.Submitted() && p.cursor >= 0 && p.cursor < document.Len() {
		row, _ := document.Row(p.cursor)
		p.action("open", "", row.Path, fmt.Sprint(row.Line), "button", false)
	} else if table.Changed() && !p.selectionSubmitted && p.selectionDirty() {
		p.submitSelection("", "button")
	}
}

// Only defaults change with the viewport. TableLayout retains explicit widths.
func resultWidths(width float32) (float32, float32) {
	if width <= 0 || width >= 820 {
		return 350, 60
	}
	return max(90, width*.42), 48
}
