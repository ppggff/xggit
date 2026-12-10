package settingsui

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/settingsview"
	"xggit/internal/viewui"
)

func (r *Runtime) searchBar(c *ui.Context) string {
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
	return query
}

func (r *Runtime) searchResults(c *ui.Context, query string) {
	words := strings.Fields(strings.ToLower(query))
	v := r.frame.Values()
	fields := r.frame.Fields()
	ui.Scroll(c.Key("settings-search-results")).FillWidth().Grow(1).MinHeight(0).
		Label(r.frame.Text("设置搜索结果")).Children(func() {
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			found := false
			for _, category := range settingsview.Categories() {
				categoryLabel := r.frame.Text(category.Label)
				categoryDescription := strings.ToLower(r.frame.Text(category.Tooltip))
				for _, field := range fields {
					if settingsview.FieldCategory(field.Name) != category.Value || !matchesSettingsSearch(field, words, categoryDescription) {
						continue
					}
					found = true
					r.searchResult(c.Key(v.FormToken+":"+field.Name), field, categoryLabel, v.Git.SettingsBusy)
				}
			}
			if !found {
				ui.Text(c, r.frame.Text("没有匹配的设置项")).TextColor(c.Theme().TextMuted).Padding(6)
			}
		})
	})
}

func matchesSettingsSearch(field settingsview.Field, words []string, categoryDescription string) bool {
	text := strings.ToLower(field.Name+" "+field.Label+" "+field.Header) + " " + categoryDescription
	if field.Label == "" || field.Kind == settingsview.Text {
		text += " " + strings.ToLower(field.Caption)
	}
	switch field.Name {
	case "font", "fontSize":
		text += " 字体 字号 font"
	case "columns":
		text += " 单栏 双栏 column"
	case "showWhitespace":
		text += " 空白 不可见字符 diff whitespace"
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

func (r *Runtime) searchResult(c *ui.Context, field settingsview.Field, category string, disabled bool) {
	label := field.Label
	if label == "" {
		label = field.Caption
	}
	button := ui.ButtonBase(c).Role(ui.RoleButton).Label(label+" · "+category).Tooltip(label).
		FillWidth().MinWidth(0).MinHeight(28).Padding(4, 8).Radius(4).Disabled(disabled)
	if button.FocusVisible() || !r.frame.Values().NoResultHover && button.Hovered() {
		button.Background(c.Theme().SurfaceHover)
	}
	button.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).Grow(1).MinWidth(0).SingleLine().Ellipsis("…")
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
