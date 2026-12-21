package historyui

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"xggit/internal/historyview"
	"xggit/internal/viewui"
)

// The chooser is transient component state; only a confirmed type emits the
// existing search.input intent. It never replaces or submits the query draft.
func (p *pane) openSearchKinds() {
	p.kindOpen, p.kindFocus, p.kindFilter, p.kindCursor = true, true, "", 0
}

func (p *pane) searchKinds(c *ui.Context, v historyview.Values) {
	label := p.frame.Text("综合")
	for _, kind := range v.Kinds {
		if kind.ID == v.Kind {
			label = kind.Label
		}
	}
	button := ui.Button(c.Key("search-kind"), label+" ▾").Disabled(v.FindInputDisabled).Border(0, c.Theme().Surface).Padding(1, 6).Shrink(0).Height(viewui.SearchFieldButtonHeight).Label(p.frame.Text("选择搜索类型")).Tooltip(p.frame.Text("/ 选择类型；默认综合搜索"))
	if button.Clicked() {
		p.openSearchKinds()
	}
	ui.Popover(c, button, &p.kindOpen, func() {
		ui.Column(c).Width(min(float32(300), max(float32(180), c.Root().Bounds().W-24))).Padding(5).Gap(3).Children(func() {
			filter := ui.TextInput(c.Key("kind-filter"), &p.kindFilter).Label(p.frame.Text("筛选搜索类型")).Placeholder(p.frame.Text("输入类型名称…")).FillWidth()
			if p.kindFocus {
				filter.Focus()
				p.kindFocus = false
			}
			if filter.Changed() {
				if !filter.Composing() && (p.kindFilter == "(" || p.kindFilter == ")") {
					p.action(v, historyview.Edit, "", "kind", "syntax:"+p.kindFilter, "", "button", false)
					p.kindOpen = false
					p.focusQuery = true
					p.focusAfter = v.Token
				}
				p.kindCursor = 0
			}
			choices := searchKindChoices(v.Kinds, p.kindFilter)
			if len(choices) > 0 {
				p.kindCursor = min(max(p.kindCursor, 0), len(choices)-1)
			}
			choose := func(index int) {
				if index < 0 || index >= len(choices) {
					return
				}
				p.action(v, historyview.Edit, "", "kind", choices[index].ID, "", "button", false)
				p.kindOpen = false
				p.focusQuery = true
				if v.Expression || strings.HasPrefix(choices[index].ID, "syntax:") {
					p.focusAfter = v.Token
				}
			}
			composing := filter.Composing()
			filter.HandleInput(func(event ui.InputEvent) bool {
				if composing || event.Kind != ui.InputKeyDown || event.Mods != 0 {
					return false
				}
				switch event.Key {
				case ui.KeySpace:
					for i, k := range choices {
						if kindAlias(k.ID) == strings.ToLower(p.kindFilter) {
							choose(i)
							return true
						}
					}
				case ui.KeyDown:
					if len(choices) > 0 {
						p.kindCursor = (p.kindCursor + 1) % len(choices)
					}
					return true
				case ui.KeyUp:
					if len(choices) > 0 {
						p.kindCursor = (p.kindCursor + len(choices) - 1) % len(choices)
					}
					return true
				case ui.KeyEnter:
					choose(p.kindCursor)
					return true
				}
				return false
			})
			if len(choices) > 0 {
				list, reveal := viewui.ChoiceList(c, button, p.kindFilter, p.kindCursor, len(choices), 26, 3)
				list.Children(func() {
					ui.Column(c).FillWidth().Gap(3).Children(func() {
						for i, kind := range choices {
							label := kind.Label
							label += "    /" + kindAlias(kind.ID)
							item := ui.Button(c.Key(kind.ID), label).Label(kind.Label).FillWidth().Justify(ui.Start).Height(26)
							if i == p.kindCursor {
								item.Background(c.Theme().Selection)
								if reveal {
									item.ScrollIntoView()
								}
							}
							if item.Clicked() {
								choose(i)
							}
						}
					})
				})
			}
			if len(choices) == 0 {
				ui.Text(c, p.frame.Text("没有匹配的搜索类型")).Padding(5)
			}
		})
	})
}

func kindAlias(id string) string {
	if strings.HasPrefix(id, "syntax:") {
		return strings.TrimPrefix(id, "syntax:")
	}
	switch id {
	case "commit":
		return "all"
	case "pickaxe":
		return "change"
	case "ref":
		return "go"
	case "branch":
		return "ref"
	}
	return id
}
func searchKindChoices(kinds []historyview.Choice, filter string) []historyview.Choice {
	var choices []historyview.Choice
	filter = strings.ToLower(strings.TrimSpace(filter))
	for _, kind := range kinds {
		label := kind.Label + " " + kindAlias(kind.ID)
		if kind.ID == "commit" {
			label += " 综合 全部"
		}
		if strings.Contains(strings.ToLower(label), filter) {
			choices = append(choices, kind)
		}
	}
	return choices
}
