// Package blameui owns the native Blame table and temporary component state.
// It accepts detached projections and emits finite semantic intentions.
package blameui

import "xggit/internal/stdwidgets"

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"xggit/internal/blameview"
	"xggit/internal/viewui"
)

type Action struct {
	Scene, DocumentID, Token, Kind, Source, Key, OID string
	Line                                             int
}
type Report struct {
	Scene, DocumentID                string
	ReadingVersion, DeliveryConsumed uint64
	Position                         stdwidgets.ListPosition
	Focused, Ready, HasColumns       bool
	Order                            []string
	Widths                           []blameview.ColumnWidth
	Actions                          []Action
	Error                            string
}
type native struct {
	lastWidth, lastHeight, lastFont  float32
	lastWrap, selectionVisible       bool
	lastSelected                     int
	reflow                           int
	frame                            blameview.Snapshot
	opening                          blameview.Snapshot
	openingItems                     []blameview.MenuItem
	list                             ui.ListState
	anchor                           stdwidgets.ListAnchor
	candidate, appliedSelected       int
	deliveryPending                  uint64
	readingVersion, deliveryConsumed uint64
	scene, document                  string
	focused, forceRestore            bool
	actions                          []Action
}
type Runtime struct{ panes map[string]*native }
type Source struct {
	runtime *Runtime
	scene   string
}

func New() *Runtime { return &Runtime{panes: map[string]*native{}} }
func (r *Runtime) ReleaseScenes(live []string) {
	for scene := range r.panes {
		if !slices.Contains(live, scene) {
			delete(r.panes, scene)
		}
	}
}
func (r *Runtime) Source(scene string) Source { return Source{runtime: r, scene: scene} }
func (s Source) Read() (Report, bool) {
	if s.runtime == nil {
		return Report{}, false
	}
	return s.runtime.Reading(s.scene)
}
func (r *Runtime) Reading(scene string) (Report, bool) {
	p := r.panes[scene]
	if p == nil {
		return Report{}, false
	}
	return Report{Scene: p.scene, DocumentID: p.document, ReadingVersion: p.readingVersion, DeliveryConsumed: p.deliveryConsumed, Position: p.anchor.Position(), Focused: p.focused, Ready: p.frame.Values().Ready}, true
}
func (r *Runtime) Focus(c *ui.Context, scene string) bool {
	p := r.panes[scene]
	return p != nil && p.list.Focus(c)
}
func (r *Runtime) Focused(c *ui.Context, scene string) bool {
	p := r.panes[scene]
	return p != nil && p.list.Focused(c)
}
func (r *Runtime) FocusWithin(c *ui.Context, scene string) bool {
	p := r.panes[scene]
	return p != nil && p.list.FocusWithin(c)
}
func (r *Runtime) Reject(scene string) {
	if p := r.panes[scene]; p != nil {
		p.forceRestore = true
		p.actions = nil
	}
}
func (p *native) mount(frame blameview.Snapshot) string {
	values, document, reading := frame.Values(), frame.Document(), frame.Reading()
	if values.Scene == "" || document.Values().ID == "" {
		return "Blame缺少原页面/正文身份"
	}
	fresh := p.scene != values.Scene || p.document != document.Values().ID
	if fresh {
		p.selectionVisible = false
		p.reflow = 0
		p.list = ui.ListState{}
		p.opening = blameview.Snapshot{}
		p.openingItems = nil
		p.deliveryConsumed = 0
	}
	if fresh || p.forceRestore || p.frame.Reading().LayoutVersion != reading.LayoutVersion {
		p.list.Columns = ui.TableLayout{Order: slices.Clone(reading.Order), Widths: map[string]float32{}}
		for _, width := range reading.Widths {
			p.list.Columns.Widths[width.ID] = width.Width
		}
	}
	if fresh || p.forceRestore || p.readingVersion != reading.Version {
		p.candidate, p.appliedSelected = values.Selected, values.Selected
		p.deliveryPending = 0
		p.anchor.Restore(&p.list, reading.Position)
		p.readingVersion = reading.Version
		p.forceRestore = false
		if hint := values.Delivery; hint.Version != 0 && hint.Version == reading.Version && hint.Row >= 0 && hint.Row < document.Len() {
			p.anchor = stdwidgets.ListAnchor{}
			p.list.ScrollTo(hint.Row, ui.Center)
			p.deliveryPending = hint.Version
		}
	} else if p.appliedSelected != values.Selected {
		// Native candidates survive only until this synchronous report is
		// accepted or rejected by the host, never as an applied business row.
		p.candidate, p.appliedSelected = values.Selected, values.Selected
	}
	p.list.Selected = &p.candidate
	p.scene, p.document, p.frame = values.Scene, document.Values().ID, frame
	return ""
}
func candidate(frame blameview.Snapshot, kind, source string, row int) Action {
	values := frame.Values()
	action := Action{Scene: values.Scene, DocumentID: frame.Document().Values().ID, Token: values.Token, Kind: kind, Source: source}
	if line, ok := frame.Document().Row(row); ok {
		action.Line, action.OID = line.Line, line.OID
	}
	return action
}
func (p *native) send(action Action) {
	values := p.frame.Values()
	if action.Scene != p.scene || action.DocumentID != p.document || action.Token != values.Token || values.Disabled {
		return
	}
	p.actions = append(p.actions, action)
}
func (p *native) columns() ([]string, []blameview.ColumnWidth) {
	widths := []blameview.ColumnWidth{}
	for id, width := range p.list.Columns.Widths {
		widths = append(widths, blameview.ColumnWidth{ID: id, Width: width})
	}
	slices.SortFunc(widths, func(a, b blameview.ColumnWidth) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	return slices.Clone(p.list.Columns.Order), widths
}
func renderMenu(m *ui.Menu, items []blameview.MenuItem) string {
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
func menuContains(items []blameview.MenuItem, key string) bool {
	for _, item := range items {
		if item.Key == key && !item.Disabled || menuContains(item.Children, key) {
			return true
		}
	}
	return false
}
func (p *native) menu(m *ui.Menu, frame blameview.Snapshot, items []blameview.MenuItem) {
	chosen := renderMenu(m, items)
	if chosen == "" {
		p.opening, p.openingItems = frame, items
		return
	}
	// Native SDK rebuilds the menu to consume Chosen. Keep the original opening
	// projection, rather than granting that later callback the current frame.
	if menuContains(p.openingItems, chosen) {
		action := candidate(p.opening, "menu", "menu", -1)
		action.Key = chosen
		p.send(action)
	}
	p.opening, p.openingItems = blameview.Snapshot{}, nil
}
func short(oid string, length int) string {
	if length <= 0 {
		length = 8
	}
	return oid[:min(length, len(oid))]
}
func (p *native) toolbar(c *ui.Context, frame blameview.Snapshot, width float32) {
	values, document, options := frame.Values(), frame.Document(), frame.Options()
	ui.Row(c.Key("blame-toolbar")).FillWidth().MinWidth(0).Gap(5).Padding(4, 6).Children(func() {
		title := "Blame · " + frame.Text("basename")
		if row, ok := document.Row(values.Selected); ok && width > 0 && width < 700 && row.Author != "" {
			title = fmt.Sprintf("%d · %s · %s", row.Line, row.Author, short(row.OID, options.HashLength))
		}
		ui.Text(c, title+" @ "+short(document.Values().Revision, options.HashLength)).Bold().SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Grow(1).Tooltip(document.Values().Path + " @ " + document.Values().Revision)
		for _, button := range []struct {
			kind, label string
			icon        *ui.SVG
			disabled    bool
		}{
			{"previous-commit", "previous", options.UpIcon, values.PreviousDisabled},
			{"next-commit", "next", options.DownIcon, values.NextDisabled},
		} {
			enabled := !values.Disabled && !button.disabled
			b := ui.ButtonBase(c.Key(button.kind)).Role(ui.RoleButton).Label(frame.Text(button.label)).Tooltip(frame.Text(button.label+"-tip")).Disabled(!enabled).Size(24, 24)
			b.Children(func() { ui.Icon(c, button.icon).Size(14, 14) })
			if stdwidgets.GuardedClick(b, values.Token, enabled) {
				p.send(candidate(frame, button.kind, "button", -1))
			}
		}
		enabled := !values.Disabled && !values.OpenDisabled
		open := ui.Button(c.Key("open"), frame.Text("open")).Tooltip(frame.Text("open-tip")).Disabled(!enabled)
		if stdwidgets.GuardedClick(open, values.Token, enabled) {
			p.send(candidate(frame, "open", "button", values.Selected))
		}
	})
	if failure := frame.Text("error"); failure != "" && failure != "error" {
		ui.Text(c, failure).TextColor(c.Theme().Danger).Padding(4)
	}
}

func (r *Runtime) Render(c *ui.Context, frame blameview.Snapshot) Report {
	values := frame.Values()
	p := r.panes[values.Scene]
	if p == nil {
		p = &native{}
		r.panes[values.Scene] = p
	}
	if err := p.mount(frame); err != "" {
		return Report{Error: err}
	}
	c = c.Key(values.Scene)
	options, document := frame.Options(), frame.Document()
	area := ui.Column(c).Fill()
	area.Children(func() {
		bounds := area.Bounds()
		// Anchor only a selection that was on screen before the reflow.
		firstVisible, lastVisible := p.list.Visible()
		resized := bounds.W != p.lastWidth || bounds.H != p.lastHeight || p.lastFont != options.FontSize || p.lastWrap != options.Wrap
		if p.lastSelected != values.Selected || p.deliveryPending != 0 {
			p.reflow = 0
		} else if resized && p.selectionVisible {
			p.reflow = 3
		}
		p.lastWidth, p.lastHeight, p.lastFont, p.lastWrap = bounds.W, bounds.H, options.FontSize, options.Wrap
		p.lastSelected = values.Selected
		p.selectionVisible = values.Selected >= firstVisible && values.Selected <= lastVisible && values.Selected >= 0
		if p.reflow > 0 {
			if !p.selectionVisible && values.Selected >= 0 {
				p.list.ScrollIntoView(values.Selected)
			}
			p.reflow--
			c.Invalidate()
		}
		p.toolbar(c, frame, bounds.W)
		c := c.Key(p.document)
		columns := []ui.TableColumn{{ID: "commit", Title: frame.Text("commit"), Width: float32(min(180, max(88, options.HashLength*7)))}}
		keys := []string{"commit"}
		if area.Bounds().W == 0 || area.Bounds().W >= 700 {
			columns = append(columns, ui.TableColumn{ID: "author", Title: frame.Text("author"), Width: 110})
			keys = append(keys, "author")
		}
		columns = append(columns, ui.TableColumn{ID: "line", Title: frame.Text("line"), Width: 45}, ui.TableColumn{ID: "text", Title: frame.Text("text")})
		keys = append(keys, "line", "text")
		p.list.Key = func(index int) any { row, _ := document.Row(index); return row.Line }
		p.list.CellMenu = func(m *ui.Menu, rowIndex, column int) {
			row, ok := document.Row(rowIndex)
			if !ok || column < 0 || column >= len(keys) {
				return
			}
			items := []blameview.MenuItem{}
			if keys[column] == "author" {
				items = append(items, frame.Menu(row.AuthorMenu)...)
				items = append(items, blameview.MenuItem{Separator: true})
			}
			items = append(items, blameview.MenuItem{Label: frame.Text("search-author"), Children: frame.Menu(row.AuthorMenu)}, blameview.MenuItem{Label: frame.Text("search-committer"), Children: frame.Menu(row.CommitterMenu)})
			p.menu(m, frame, items)
		}
		original := c.Theme()
		compact := *original
		lineHeight := options.FontSize * 1.5
		compact.Spacing = lineHeight / 8
		cellHeight := lineHeight - compact.Space(3)
		compact.FontSize = min(float32(11), cellHeight/1.2)
		if values.NoRowHover {
			compact.SurfaceHover = ui.Transparent
		}
		c.SetTheme(&compact)
		first, _ := p.list.Visible()
		table := ui.Table(c, &p.list, columns, document.Len(), func(index, column int) {
			if column == 0 {
				p.anchor.TableRow(c, index)
			}
			row, ok := document.Row(index)
			if !ok {
				return
			}
			cell := ui.Row(c).MinWidth(0).FillWidth().AlignItems(ui.Center)
			if options.Wrap && keys[column] == "text" {
				cell.MinHeight(cellHeight)
			} else {
				cell.Height(cellHeight)
			}
			continued := index > first && values.Selected != index && row.Continued
			cell.Children(func() {
				switch keys[column] {
				case "commit":
					if row.Navigable {
						link := ui.ButtonBase(c).Role(ui.RoleLink).Label(short(row.OID, options.HashLength)).FillWidth().MinWidth(0).Shrink(1).FillHeight().Justify(ui.Start).Cursor(ui.CursorPointer).Tooltip(row.Author + " · " + frame.Text("open-commit") + row.OID)
						link.Children(func() {
							if continued && !link.Hovered() && !link.FocusVisible() {
								ui.Box(c).MarginStart(5).Width(1).FillHeight().Background(c.Theme().Border).PassThrough()
								return
							}
							text := ui.Text(c, short(row.OID, options.HashLength)).Font("monospace").FontSize(min(float32(11), options.FontSize)).TextColor(viewui.CommitLinkColor(c.Theme().Dark, values.Selected == index)).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
							if link.Hovered() || link.FocusVisible() {
								text.Underline()
							}
						})
						if link.Clicked() {
							p.send(candidate(frame, "open", "button", index))
						}
					} else {
						ui.Text(c, frame.Text("uncommitted"))
					}
				case "author":
					if continued && !cell.Hovered() {
						cell.Tooltip(personTip(frame, row))
						return
					}
					ui.Text(c, row.Author).FontSize(min(float32(12), options.FontSize)).SingleLine().Tooltip(personTip(frame, row))
				case "line":
					ui.Text(c, fmt.Sprint(row.Line)).FillWidth().TextAlign(ui.End).Font("monospace").FontSize(options.FontSize).TextColor(c.Theme().TextMuted)
				case "text":
					code := ui.RichText(c, displaySpans(row.Text, row.Tokens, options.Theme, options.TabSize, options.ShowWhitespace)...).Font(options.Font).FontSize(options.FontSize).FixedLineHeight(cellHeight)
					if options.Wrap {
						code.Grow(1).Shrink(1).MinWidth(0)
					} else {
						code.SingleLine()
					}
				}
			})
		}).Grow(1).FillWidth().FontSize(compact.FontSize).LineHeight(1.2).Label(frame.Text("list")).DrawOver(func(_ *ui.Painter, _ ui.Rect) {
			if p.document == document.Values().ID && p.readingVersion == frame.Reading().Version && p.deliveryPending == values.Delivery.Version && values.Delivery.Version != 0 {
				p.deliveryConsumed = p.deliveryPending
				p.deliveryPending = 0
			}
		})
		p.anchor.TrackTable(c, &p.list, table)
		c.SetTheme(original)
		if table.Submitted() {
			p.send(candidate(frame, "open", "button", p.candidate))
		} else if table.Changed() && p.candidate != values.Selected {
			p.send(candidate(frame, "select", "button", p.candidate))
		}
		if p.list.Focused(c) {
			table.OnShortcut(ui.Alt, ui.KeyUp, func() { p.send(candidate(frame, "previous-commit", "shortcut", -1)) })
			table.OnShortcut(ui.Alt, ui.KeyDown, func() { p.send(candidate(frame, "next-commit", "shortcut", -1)) })
		}
		p.focused = p.list.Focused(c)
	})
	if p.deliveryPending != 0 {
		c.Invalidate()
	}
	report, _ := r.Reading(values.Scene)
	report.Actions = p.actions
	p.actions = nil
	order, widths := p.columns()
	reading := frame.Reading()
	if !stdwidgets.PointerHeld(c) && (!slices.Equal(order, reading.Order) || !slices.Equal(widths, reading.Widths)) {
		report.HasColumns = true
		report.Order, report.Widths = order, widths
	}
	return report
}

func personTip(frame blameview.Snapshot, row blameview.Row) string {
	identity := func(name, email string) string {
		if name == "" {
			name = frame.Text("missing")
		}
		if email != "" {
			name += " <" + email + ">"
		}
		return name
	}
	return frame.Text("author-prefix") + identity(row.Author, row.Email) + frame.Text("committer-prefix") + identity(row.Committer, row.CommitterEmail)
}
