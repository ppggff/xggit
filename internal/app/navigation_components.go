package app

// Native mount. Share presentation resources and release navigation components only when
// absent from the frame.

import (
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/sidebar"
	"xggit/internal/feature/versions"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"

	"github.com/egoist/mygo/ui"
)

// navigationModel adds the colors, icons and labels that the three components share.
func (a *App) navigationModel(c *ui.Context, values navigationview.Values) navigationview.Snapshot {
	paint := a.paint(c)
	values.Style = navigationview.Style{InputDecorated: paint.Decorated("input.border"), MenuDecorated: paint.Decorated("action.border"), InputBorder: paint.Widget("input.border"), MenuBorder: paint.Widget("action.border"), SidebarBackground: a.colors.Region(c.Theme(), "sidebar"), Highlight: a.colors.Own("search.navigation.text", c.Theme().Text), SelectedHighlight: a.colors.Own("search.navigation.text.selected", c.Theme().AccentText)}
	icons := make([]navigationview.Icon, 0, len(appIcons))
	for name, image := range appIcons {
		color := paint.Control(name)
		icons = append(icons, navigationview.Icon{Name: name, Image: image, Color: color})
	}
	groups := [][]string{versions.PanelLabels(), navigator.PanelLabels(), sidebar.PanelLabels()}
	total := 0
	for _, keys := range groups {
		total += len(keys)
	}
	labels := make(map[string]string, total)
	for _, keys := range groups {
		for _, label := range keys {
			labels[label] = localize(c.Locale(), label)
		}
	}
	return navigationview.New(values, icons, labels)
}

// Embedded native lists can only be released in a frame where their original
// scene is absent, never after building a list that still awaits layout.
func (a *App) releaseAbsentNavigationComponents() {
	a.releaseAbsentSidebar()
	if a.navigationUI == nil {
		return
	}
	a.releaseVersions()
	if !a.navigator.Open() {
		a.navigationUI.Release(a.navigationNavigatorScene)
		a.navigationNavigatorScene = ""
	}
}

func (a *App) ensureNavigationUI() {
	if a.navigationUI == nil {
		a.navigationUI = navigationui.New()
	}
}
