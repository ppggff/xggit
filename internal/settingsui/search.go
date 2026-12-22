package settingsui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/settingsview"
	"xggit/internal/viewui"
)

func (r *Runtime) searchBar(c *ui.Context) (string, string) {
	key := ""
	v := r.frame.Values()
	query := v.SearchQuery
	c = c.Key("search-settings")
	ui.Row(c).FillWidth().Shrink(0).Gap(6).Children(func() {
		label := r.frame.Text("搜索设置项")
		edit := viewui.TextInput(c, settingsview.SearchInputKey, v.Scene, query,
			viewui.TextDecoration{Decorated: v.Style.InputDecorated, Border: v.Style.InputBorder})
		edit.Element.Grow(1).MinWidth(60).Label(label).Placeholder(label).Disabled(v.Git.SettingsBusy)
		r.report.Inputs = append(r.report.Inputs, Input{settingsview.SearchInputKey, edit.Element})
		if edit.Element.Changed() {
			query = edit.Value
		}
		if v.SearchQuery != "" {
			composing := edit.Element.Composing()
			if !v.Git.SettingsBusy && !edit.Element.Changed() && !composing {
				if edit.Element.Shortcut(0, ui.KeyEscape) {
					query = ""
				}
				edit.Element.HandleInput(func(event ui.InputEvent) bool {
					if event.Kind != ui.InputKeyDown || event.Mods != 0 {
						return false
					}
					switch event.Key {
					case ui.KeyDown:
						r.pendingSearchKey = "next"
					case ui.KeyUp:
						r.pendingSearchKey = "previous"
					case ui.KeyEnter:
						r.pendingSearchKey = "activate"
					default:
						return false
					}
					r.pendingSearchToken = v.FormToken
					return true
				})
				if r.pendingSearchToken == v.FormToken {
					key = r.pendingSearchKey
				}
			}
			clear := r.frame.Text("清除设置搜索")
			button := ui.ButtonBase(c.Key("clear")).Role(ui.RoleButton).Label(clear).Tooltip(clear).
				Size(26, 24).Shrink(0).Radius(3).Disabled(v.Git.SettingsBusy)
			if button.Hovered() || button.FocusVisible() {
				button.Background(c.Theme().SurfaceHover)
			}
			button.Children(func() { ui.Text(c, "×").FontSize(16).TextColor(c.Theme().TextMuted) })
			if button.Clicked() {
				query = ""
				edit.Element.Focus()
			}
		}
	})
	r.pendingSearchToken, r.pendingSearchKey = "", ""
	return query, key
}

func (r *Runtime) searchResults(c *ui.Context, query, key string) {
	v := r.frame.Values()
	words := strings.Fields(strings.ToLower(query))
	fields := r.frame.Fields()
	type result struct {
		field    settingsview.Field
		category string
	}
	var results []result
	for _, cat := range settingsview.Categories() {
		desc := strings.ToLower(r.frame.Text(cat.Tooltip))
		for _, field := range fields {
			if !field.Hidden && settingsview.FieldCategory(field.Name) == cat.Value && matchesSettingsSearch(field, words, desc) {
				results = append(results, result{field, r.frame.Text(cat.Label)})
			}
		}
	}
	fresh := r.searchScene != v.Scene || r.searchQuery != query
	if fresh {
		r.searchScene, r.searchQuery, r.searchIndex = v.Scene, query, 0
	}
	if n := len(results); n > 0 {
		r.searchIndex = min(n-1, r.searchIndex)
		switch key {
		case "next":
			r.searchIndex = (r.searchIndex + 1) % n
		case "previous":
			r.searchIndex = (r.searchIndex + n - 1) % n
		case "activate":
			r.emit(Reveal, "", results[r.searchIndex].field.Name, "shortcut")
		}
	}
	ui.Scroll(c.Key("settings-search-results")).FillWidth().Grow(1).MinHeight(0).Label(r.frame.Text("设置搜索结果")).Children(func() {
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			for i, res := range results {
				r.searchResult(c.Key(v.FormToken+":"+res.field.Name), res.field, res.category, v.Git.SettingsBusy, i == r.searchIndex, fresh || key != "")
			}
			if len(results) == 0 {
				ui.Text(c, r.frame.Text("没有匹配的设置项")).TextColor(c.Theme().TextMuted).Padding(6)
			}
		})
	})
}

func matchesSettingsSearch(field settingsview.Field, words []string, categoryDescription string) bool {
	text := strings.ToLower(field.Name+" "+field.Label+" "+field.Header) + " " + categoryDescription
	if field.Label == "" || field.Kind == settingsview.Text || field.Kind == settingsview.Toggle {
		text += " " + strings.ToLower(field.Caption)
	}
	switch field.Name {
	case "font", "fontSize":
		text += " 字体 字号 font"
	case "columns":
		text += " 单栏 双栏 column"
	case "showWhitespace":
		text += " 空白 新页显示不可见字符 diff whitespace show whitespace in new pages"
	case "diffWrap", "sourceWrap", "blameWrap", "searchContextWrap", "markdownCodeWrap", "commandOutputWrap":
		text += " 自动换行 折行 soft wrap"
	}
	for _, word := range words {
		if !strings.Contains(text, word) {
			return false
		}
	}
	return true
}

func (r *Runtime) searchResult(c *ui.Context, field settingsview.Field, category string, disabled, selected, reveal bool) {
	label := field.Label
	if label == "" || field.Kind == settingsview.Toggle && field.Caption != "" && strings.Contains(strings.ToLower(field.Caption), strings.ToLower(r.frame.Values().SearchQuery)) {
		label = field.Caption
	}
	if field.Name == "showWhitespace" {
		label = field.Label + " · " + field.Caption
	}
	button := ui.ButtonBase(c).Role(ui.RoleButton).Label(label+" · "+category).Tooltip(label).
		FillWidth().MinWidth(0).MinHeight(28).Padding(4, 8).Radius(4).Disabled(disabled)
	if selected {
		button.Background(c.Theme().Selection)
		if reveal {
			button.ScrollIntoView()
		}
	} else if button.FocusVisible() || !r.frame.Values().NoResultHover && button.Hovered() {
		button.Background(c.Theme().SurfaceHover)
	}
	button.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
			if selected {
				ui.Text(c, "↵").TextColor(c.Theme().TextMuted).Shrink(0)
			}
			ui.Text(c, category).TextColor(c.Theme().TextMuted).FontSize(11).SingleLine().Shrink(0)
		})
	})
	if button.Clicked() {
		r.emit(Reveal, "", field.Name, "button")
	}
}

func (r *Runtime) highlight(c *ui.Context, row ui.Element, name string, v settingsview.Values) {
	if name != v.RevealedField || v.RevealVersion == 0 {
		return
	}
	if r.revealVersion != v.RevealVersion {
		const duration = 3500 * time.Millisecond
		r.revealVersion, r.revealUntil = v.RevealVersion, c.Now().Add(duration)
		row.ScrollIntoView()
		c.After(duration)
	}
	if c.Now().Before(r.revealUntil) {
		row.Radius(4).Background(c.Theme().Selection)
	}
}
