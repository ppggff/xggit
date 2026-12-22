package navigationui

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"unicode/utf8"
	"xggit/internal/navigationview"
	"xggit/internal/viewui"
)

const (
	navigatorWidth     float32 = 620
	navigatorRowHeight float32 = 28
	navigatorRows      float32 = 12
)

func (p *nativePane) openNavigatorCategories() {
	p.categoryOpen, p.categoryFocus, p.categoryFilter, p.categoryRow = true, true, "", 0
}

func (p *nativePane) navigatorCategories(c *ui.Context, n navigationview.Navigator, base Action) {
	button := ui.Button(c.Key("category"), "/").Height(viewui.SearchFieldButtonHeight).
		Label(p.frame.Text("跳转类型")).Tooltip(p.frame.Text("/ 选择跳转类型"))
	if button.Clicked() {
		p.openNavigatorCategories()
	}
	ui.Popover(c, button, &p.categoryOpen, func() {
		ui.Column(c).Width(min(float32(240), max(float32(150), c.Root().Bounds().W-28))).Padding(5).Gap(2).Children(func() {
			filter := ui.TextInput(c.Key("category-filter"), &p.categoryFilter).
				Label(p.frame.Text("筛选跳转类型")).Placeholder(p.frame.Text("输入类型名称…")).FillWidth()
			if p.categoryFocus {
				filter.Focus()
				p.categoryFocus = false
			}
			if filter.Changed() {
				p.categoryRow = 0
			}
			text := strings.ToLower(strings.TrimSpace(p.categoryFilter))
			var choices []navigationview.Choice
			for _, choice := range n.Categories {
				if strings.Contains(strings.ToLower(choice.Label+" "+choice.ID), text) {
					choices = append(choices, choice)
				}
			}
			p.categoryRow = max(0, min(p.categoryRow, len(choices)-1))
			choose := func(i int, source string) {
				if i < len(choices) {
					p.action(base, navigationview.Category, "", choices[i].ID, "", "", source, false)
					p.categoryOpen = false
				}
			}
			composing := filter.Composing()
			filter.HandleInput(func(event ui.InputEvent) bool {
				if composing || event.Kind != ui.InputKeyDown || event.Mods != 0 || len(choices) == 0 {
					return false
				}
				switch event.Key {
				case ui.KeyDown:
					p.categoryRow = (p.categoryRow + 1) % len(choices)
				case ui.KeyUp:
					p.categoryRow = (p.categoryRow + len(choices) - 1) % len(choices)
				case ui.KeyEnter:
					choose(p.categoryRow, "shortcut")
				default:
					return false
				}
				return true
			})
			if len(choices) > 0 {
				list, reveal := viewui.ChoiceList(c, button, p.categoryFilter, p.categoryRow, len(choices), 24, 2)
				list.Children(func() {
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						for i, choice := range choices {
							item := ui.Button(c.Key(choice.ID), choice.Label).Label(choice.Label).FillWidth().Justify(ui.Start).Height(24)
							if i == p.categoryRow {
								item.Background(c.Theme().Selection)
								if reveal {
									item.ScrollIntoView()
								}
							}
							if item.Clicked() {
								choose(i, "button")
							}
						}
					})
				})
			}
			if len(choices) == 0 {
				ui.Text(c, p.frame.Text("没有匹配的跳转类型")).Padding(5)
			}
		})
	})
}

func navigationSpans(text string, positions []int, normal, highlight ui.Color) []ui.Span {
	marked := map[int]bool{}
	for _, pos := range positions {
		marked[pos] = true
	}
	var spans []ui.Span
	for i, char := range []rune(text) {
		weight, color := 400, normal
		if marked[i] {
			weight, color = 650, highlight
		}
		if len(spans) > 0 && spans[len(spans)-1].Weight == weight {
			spans[len(spans)-1].Text += string(char)
		} else {
			spans = append(spans, ui.Span{Text: string(char), Weight: weight, Color: color, Underline: marked[i]})
		}
	}
	return spans
}
func (r *Runtime) Navigator(c *ui.Context, frame navigationview.Snapshot) Report {
	p := &r.navigator
	p.frame = frame
	v := frame.Values()
	n := v.Navigator
	p.mount(n.Scene, n.Reading, n.RevealSerial, n.RevealIndex)
	base := Action{Scene: n.Scene, Token: n.Token}
	p.focus.Begin(c, n.Scene)
	defer p.focus.End()
	size := c.Root().Bounds()
	width, height := size.W, size.H
	if width <= 0 {
		width = 1000
	}
	if height <= 0 {
		height = 700
	}
	open := n.Open
	c = c.Key(n.Scene)
	ui.DialogBase(c, &open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, .35)).Padding(64, 16, 16).Justify(ui.Start).AlignItems(ui.Center)
		panel.Width(min(navigatorWidth, width-32)).MaxHeight(height-80).Background(c.Theme().Background).Border(1, c.Theme().Border).Radius(11).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .3)).Label(frame.Text("快速跳转"))
		ui.Row(c).FillWidth().Padding(10, 10, 7).Children(func() {
			decoration := viewui.TextDecoration{Decorated: v.Style.InputDecorated, Border: v.Style.InputBorder}
			group := viewui.SearchFieldGroup(c.Key("search-group"), decoration)
			group.Children(func() {
				resetCategory := false
				for _, choice := range n.Categories {
					if choice.ID == n.Category && choice.ID != "all" {
						resetCategory = ui.Button(c.Key("clear-category"), choice.Label+" ×").Height(viewui.SearchFieldButtonHeight).
							Label(frame.Text("恢复全部跳转类型")).Clicked()
						break
					}
				}
				edit := viewui.TextInput(c, "navigator", n.QueryLifetime, n.Query, decoration)
				input := edit.Element.Label(frame.Text("快速跳转输入")).Placeholder(frame.Text("搜索或跳转…")).
					Grow(1).Shrink(1).MinWidth(0).Border(0, c.Theme().Border).Radius(0).OnSubmit(func() {
					if !p.composing && !p.categoryOpen {
						p.submit = true
					}
				})
				if input.FocusVisible() {
					group.Border(1, c.Theme().Focus)
				}
				p.report.Inputs = append(p.report.Inputs, Input{"navigator", input})
				p.composing = input.Composing()
				if input.Changed() {
					if !p.composing && n.Query == "" && edit.Value == "/" {
						p.openNavigatorCategories()
					} else {
						p.action(base, navigationview.Input, "query", edit.Value, "", "", "button", false)
					}
				}
				start, end := input.TextSelection()
				input.HandleInput(func(event ui.InputEvent) bool {
					if !p.composing && start == 0 && end == 0 && (event.Kind == ui.InputText && event.Text == "/" || event.Kind == ui.InputKeyDown && event.Key == ui.KeySlash && event.Mods == 0) {
						p.openNavigatorCategories()
						return true
					}
					return p.composing && event.Kind == ui.InputKeyDown && event.Mods == 0 && (event.Key == ui.KeyEnter || event.Key == ui.KeyUp || event.Key == ui.KeyDown || event.Key == ui.KeyEscape)
				})
				if n.FocusSerial != 0 && p.focusSerial != n.FocusSerial {
					input.Focus().SetTextSelection(0, utf8.RuneCountInString(n.Query))
					p.focusSerial = n.FocusSerial
					p.report.FocusConsumed = n.FocusSerial
				}
				if !p.composing && !p.categoryOpen && len(n.Rows) > 0 {
					if input.Shortcut(0, ui.KeyDown) {
						p.action(base, navigationview.Select, "", "", "", "next", "shortcut", false)
					}
					if input.Shortcut(0, ui.KeyUp) {
						p.action(base, navigationview.Select, "", "", "", "previous", "shortcut", false)
					}
				}
				if resetCategory {
					p.action(base, navigationview.Category, "", "all", "", "", "button", false)
					input.Focus()
				}
				p.navigatorCategories(c, n, base)
			})
		})
		if n.Error != "" {
			ui.Text(c, n.Error).TextColor(c.Theme().Danger).FontSize(11).Padding(4, 8)
		}
		if len(n.Rows) == 0 {
			ui.Text(c, frame.Text("没有匹配的目标 · 试试其他文字或类型")).TextColor(c.Theme().TextMuted).Padding(16, 10)
		} else {
			// Whole rows only, so the last visible target is never cut.
			room := height - 190
			if n.Error != "" {
				room -= 24
			}
			visible := min(navigatorRows, float32(len(n.Rows)), max(1, float32(int(room/navigatorRowHeight))))
			selectedRow := n.Selected
			p.list.Selected = &selectedRow
			p.list.Key = func(i int) any { return n.Scene + ":" + n.Rows[i].ID }
			var list ui.Element
			viewui.ListHover(c, n.NoRowHover).FillWidth().Children(func() {
				list = ui.List(c, &p.list, len(n.Rows), func(i int) {
					p.anchor.Row(c, i)
					candidate := n.Rows[i]
					row := ui.Row(c.Key(candidate.Key)).FillWidth().MinWidth(0).Height(navigatorRowHeight).Padding(0, 10).Gap(8).AlignItems(ui.Center).Label(candidate.Title + " · " + candidate.KindLabel).Description(candidate.Description)
					row.OnClick(func() { p.action(base, navigationview.Activate, "", "", candidate.ID, "", "palette", false) })
					row.HandleInput(func(event ui.InputEvent) bool {
						if !n.NoRowHover && event.Kind == ui.InputPointerMove && !candidate.Disabled {
							p.action(base, navigationview.Select, "", "", candidate.ID, "", "internal", false)
							return true
						}
						return false
					})
					if len(candidate.Menu) > 0 {
						row.ContextMenu(func(menu *ui.Menu) { p.report.Actions = append(p.report.Actions, Menu(menu, candidate.Menu, base)...) })
					}
					selected := i == n.Selected
					fg, secondary, highlight := c.Theme().Text, c.Theme().TextMuted, v.Style.Highlight
					if selected {
						row.Background(c.Theme().Accent)
						fg, secondary, highlight = c.Theme().AccentText, c.Theme().AccentText, v.Style.SelectedHighlight
					}
					if candidate.Disabled {
						fg, highlight = c.Theme().TextMuted, c.Theme().TextMuted
					}
					row.Children(func() {
						p.icon(c, candidate.Icon).TextColor(secondary).Shrink(0)
						lead := min(candidate.Lead, utf8.RuneCountInString(candidate.Title))
						title, marks := []rune(candidate.Title), candidate.Highlight
						if lead > 0 {
							ui.RichText(c, navigationSpans(string(title[:lead]), marks, secondary, highlight)...).Font("monospace").FontSize(11).SingleLine().Shrink(0)
							title = title[min(lead+1, len(title)):]
							shifted := make([]int, 0, len(marks))
							for _, mark := range marks {
								if mark > lead {
									shifted = append(shifted, mark-lead-1)
								}
							}
							marks = shifted
						}
						ui.RichText(c, navigationSpans(string(title), marks, fg, highlight)...).FontSize(12).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
						ui.Text(c, candidate.Subtitle).FontSize(11).TextColor(secondary).SingleLine().Ellipsis("…").MinWidth(0).Basis(0).Grow(1).Shrink(1)
						ui.Text(c, candidate.Mark).FontSize(10).TextColor(secondary).Shrink(0)
						if candidate.Recent {
							p.icon(c, "recent").TextColor(secondary).Tooltip(frame.Text("最近")).Shrink(0)
						}
						if candidate.ShowKind {
							ui.Text(c, candidate.KindLabel).FontSize(10).TextColor(secondary).Shrink(0)
						}
					})
				}).Height(visible * navigatorRowHeight).FillWidth().Label(frame.Text("跳转候选"))
			})

			p.anchor.Track(c, &p.list, list)
			var current navigationview.Candidate
			if n.Selected >= 0 && n.Selected < len(n.Rows) {
				current = n.Rows[n.Selected]
			}
			ui.Box(c).Height(1).FillWidth().Background(c.Theme().Border)
			hintWidth, _ := c.MeasureText(0, ui.Span{Text: current.ActionHint, Size: 11})
			inner := min(navigatorWidth, width-32) - 20
			hintWidth = min(hintWidth+1, inner*.6)
			ui.Row(c.Key("selected-description")).FillWidth().MinWidth(0).Height(24).Shrink(0).Margin(3, 0, 0, 0).Padding(0, 10).Gap(12).AlignItems(ui.Center).Clip().Tooltip(current.Description).Children(func() {
				ui.Text(c, current.ActionHint).SingleLine().Ellipsis("…").FontSize(11).Width(hintWidth).Shrink(0)
				ui.Text(c, viewui.MiddleFit(c, current.Summary, inner-hintWidth-12, 11)).FontSize(11).SingleLine().Ellipsis("…").MinWidth(0).Grow(1).TextColor(c.Theme().TextMuted).Description(current.Description)
			})
			if list.Changed() && selectedRow >= 0 && selectedRow < len(n.Rows) {
				p.action(base, navigationview.Select, "", "", n.Rows[selectedRow].ID, "", "shortcut", false)
			}
			if list.Submitted() {
				p.submit = true
			}
		}
		ui.Row(c).FillWidth().Padding(3, 10, 7).Gap(10).Children(func() {
			ui.Text(c, frame.Text("/ 类型 · ↑↓ 选择 · ↵ 打开 · Esc 关闭")).FontSize(10).TextColor(c.Theme().TextMuted).MinWidth(0).Shrink(1).Grow(1).SingleLine().Ellipsis("…")
			ui.Text(c, n.Context).FontSize(10).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).Tooltip(n.ContextTip)
			ui.Text(c, n.Count).FontSize(10).TextColor(c.Theme().TextMuted).Shrink(0)
		})
		if p.submit {
			p.submit = false
			p.action(base, navigationview.Submit, "", "", "", "", "palette", false)
		}
	})
	if n.Open && !open {
		p.action(base, navigationview.Close, "", "", "", "", "internal", false)
	}
	p.report.Scene = n.Scene
	p.report.Reading = navigationview.Reading{Position: p.anchor.Position(), Version: p.version}
	return p.drain()
}
