package historyui

import (
	"github.com/egoist/mygo/ui"
	"slices"
	"unicode/utf8"
	"xggit/internal/historyview"
	"xggit/internal/viewui"
)

func (p *pane) icon(c *ui.Context, name string) ui.Element {
	icon := p.frame.Icon(name)
	return ui.Icon(c, icon.Image).TextColor(icon.Color)
}
func (p *pane) control(c *ui.Context, v historyview.Values, control historyview.Control) ui.Element {
	b := ui.ButtonBase(c.Key(control.Key)).Role(ui.RoleButton).Label(control.Label).Tooltip(control.Tooltip).Disabled(control.Disabled).MinWidth(0).Padding(3, 5).Radius(3)
	if control.Selected {
		b.Background(c.Theme().Accent)
	} else if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() {
		if control.Key != "" && control.Key == v.Compare.Key && v.FixedComparison {
			arrow := "▸ "
			if v.ComparisonOpen {
				arrow = "▾ "
			}
			ui.Text(c, arrow+control.Label).SingleLine()
		} else if control.Icon != "" {
			p.icon(c, control.Icon).Size(14, 14)
		} else {
			ui.Text(c, control.Label).SingleLine().Ellipsis("…")
		}
	})
	if b.Clicked() {
		p.action(v, historyview.Button, control.Key, "", "", "", "button", false)
	}
	return b
}
func (p *pane) menuItems(menu *ui.Menu, v historyview.Values, items []historyview.MenuItem) {
	for _, item := range items {
		if item.Separator {
			menu.Separator()
			continue
		}
		if len(item.Children) > 0 {
			menu.Submenu(item.Label, func(child *ui.Menu) { p.menuItems(child, v, item.Children) })
			continue
		}
		if menu.Item(item.Label).Disabled(item.Disabled).Checked(item.Checked).Chosen() {
			p.action(v, historyview.MenuAction, item.Key, "", "", "", "menu", false)
		}
	}
}
func (p *pane) menuButton(c *ui.Context, v historyview.Values, key, label string, items []historyview.MenuItem) ui.Element {
	b := ui.MenuButton(c.Key(key), label, func(menu *ui.Menu) { p.menuItems(menu, v, items) }).Height(24).Padding(2, 7).Gap(4).AlignItems(ui.Center)
	style := p.frame.Style()
	if style.MenuDecorated {
		b.Border(1, style.MenuBorder)
	}
	return b
}
func (p *pane) textField(c *ui.Context, v historyview.Values, name string, field historyview.Field) ui.Element {
	style := p.frame.Style()
	edit := viewui.TextInput(c, field.Key, field.Lifetime, field.Value, viewui.TextDecoration{Decorated: style.InputDecorated, Border: style.InputBorder})
	input := edit.Element.Label(field.Label).Placeholder(field.Placeholder).MinWidth(0)
	if name == "query" {
		input.Disabled(v.FindInputDisabled)
		p.queryObservation = edit.Observation
	}
	p.report.Inputs = append(p.report.Inputs, Input{field.Key, input})
	if p.composing == nil {
		p.composing = map[string]bool{}
	}
	input.OnSubmit(func() {
		if !p.composing[name] {
			if name == "query" {
				if v.SyntaxHint == "" {
					if !v.Search.Disabled {
						p.submitKey = v.Search.Key
					}
				} else if !v.LocateMode && field.Value != "" && field.Value[len(field.Value)-1] != ' ' {
					p.action(v, historyview.Edit, "", "query", field.Value+" ", "", "shortcut", false)
					p.focusQuery = true
					p.focusAfter = v.Token
				}
			} else if name == "path" || name == "since" || name == "until" {
				p.submitKey = v.AddFilter.Key
			}
		}
	})
	p.composing[name] = input.Composing()
	start, end := input.TextSelection()
	input.HandleInput(func(event ui.InputEvent) bool {
		if name == "query" && !p.composing[name] && event.Kind == ui.InputKeyDown {
			key := ""
			switch {
			case event.Key == ui.KeyEnter && event.Mods == ui.Cmd && v.LocateMode && v.SyntaxHint == "" && !v.Pin.Disabled:
				key = v.Pin.Key
			case event.Key == ui.KeyEnter && event.Mods == ui.Shift && v.LocateMode && len(v.Navigation) > 0 && !v.Navigation[0].Disabled && v.SyntaxHint == "":
				key = v.Navigation[0].Key
			case event.Key == ui.KeyEscape && event.Mods == 0 && field.Value != "":
				key = v.ClearQuery.Key
			case event.Key == ui.KeyBackspace && event.Mods == 0 && field.Value == "" && !v.LastTerm.Disabled:
				key = v.LastTerm.Key
			}
			if key != "" {
				p.action(v, historyview.Button, key, "", "", "", "shortcut", false)
				return true
			}
		}
		if name == "query" && !v.LocalSearch && !p.composing[name] && (event.Kind == ui.InputText && event.Text == "/" || event.Kind == ui.InputKeyDown && event.Key == ui.KeySlash && event.Mods == 0) {
			if start == end && (start == 0 || v.Expression && start == utf8.RuneCountInString(field.Value) && len(field.Value) > 0 && field.Value[len(field.Value)-1] == ' ') {
				p.openSearchKinds()
				return true
			}
		}
		return p.composing[name] && event.Kind == ui.InputKeyDown && event.Mods == 0 && (event.Key == ui.KeyEnter || event.Key == ui.KeyEscape || event.Key == ui.KeyDown || event.Key == ui.KeyUp)
	})

	if input.Changed() {
		if name == "query" && !v.LocalSearch && !input.Composing() && (field.Value == "" || v.Expression && len(field.Value) > 0 && field.Value[len(field.Value)-1] == ' ') && edit.Value == field.Value+"/" {
			p.openSearchKinds()
		} else {
			p.action(v, historyview.Edit, "", name, edit.Value, "", "button", false)
		}
	}
	if name == "query" && p.focusQuery && !p.kindOpen && p.focusAfter != v.Token {
		p.focusAfter = ""
		input.Focus()
		if v.Expression {
			n := utf8.RuneCountInString(field.Value)
			input.SetTextSelection(n, n)
		}
		p.focusQuery = false
	}
	if v.FocusField == name && v.FocusSerial != 0 && p.focusSerial != v.FocusSerial {
		input.Focus()
		p.focusSerial = v.FocusSerial
		p.report.FocusConsumed = v.FocusSerial
	}
	return input
}
func historySpans(text string, matches []historyview.TextRange, background, foreground ui.Color) []ui.Span {
	if !utf8.ValidString(text) {
		return []ui.Span{{Text: text}}
	}
	normalized := make([]historyview.TextRange, 0, len(matches))
	for _, match := range matches {
		if match.Start < 0 || match.End > len(text) || match.Start >= match.End {
			continue
		}
		for match.Start > 0 && !utf8.RuneStart(text[match.Start]) {
			match.Start--
		}
		for match.End < len(text) && !utf8.RuneStart(text[match.End]) {
			match.End++
		}
		normalized = append(normalized, match)
	}
	slices.SortFunc(normalized, func(a, b historyview.TextRange) int { return a.Start - b.Start })
	merged := normalized[:0]
	for _, match := range normalized {
		if len(merged) > 0 && match.Start <= merged[len(merged)-1].End {
			merged[len(merged)-1].End = max(merged[len(merged)-1].End, match.End)
		} else {
			merged = append(merged, match)
		}
	}
	var spans []ui.Span
	cursor := 0
	for _, match := range merged {
		if cursor < match.Start {
			spans = append(spans, ui.Span{Text: text[cursor:match.Start]})
		}
		spans = append(spans, ui.Span{Text: text[match.Start:match.End], Weight: 600, Color: foreground, Background: background})
		cursor = match.End
	}
	if cursor < len(text) {
		spans = append(spans, ui.Span{Text: text[cursor:]})
	}
	return spans
}
