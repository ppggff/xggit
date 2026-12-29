package sidebar

import (
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/navigationcommand"
	"xggit/internal/navigationview"
)

// Opening includes the command admission counter as well as the visible
// token, so a round trip through an identical-looking menu stays stale.
type Opening struct {
	Frame, MenuToken    string
	Admission, Sequence uint64
}

func (m MenuBuilder) Describe(opening Opening, target navigationcommand.Target, model navigationview.Snapshot, resolve func() (Row, bool)) (navigationcommand.Description, bool) {
	var items []navigationview.MenuItem
	switch target.Area {
	case "layout":
		items = m.Layout(opening.Frame)
	case "scope":
		items = m.Scope()
	case "options":
		v, _ := model.SidebarInfo()
		sorts := make([]navigationview.MenuItem, 0, len(v.Sorts)+2)
		for _, choice := range v.Sorts {
			args := MenuInput{Sort: choice.ID}
			sorts = append(sorts, m.Item(choice.Label, "sidebar.configure", args, false, choice.ID == v.Sort))
		}
		sorts = append(sorts, navigationview.MenuItem{Separator: true},
			m.Item(m.Text("文件夹优先"), "sidebar.configure", MenuInput{FoldersFirst: cmdexec.Bool(!v.FoldersFirst)}, false, v.FoldersFirst))
		modes := make([]navigationview.MenuItem, 0, len(v.Modes))
		for _, choice := range v.Modes {
			args := MenuInput{Mode: choice.ID}
			modes = append(modes, m.Item(choice.Label, "sidebar.configure", args, false, choice.ID == v.Mode))
		}
		items = []navigationview.MenuItem{{Label: model.Text("默认引用排序"), Children: sorts}, {Label: model.Text("侧栏显示"), Children: modes}}
	case "row":
		row, ok := resolve()
		if !ok {
			return navigationcommand.Description{}, false
		}
		if row.Header || row.Folder {
			items = m.Group(row, m.Layout(opening.Frame))
		} else {
			items = m.Reference(row)
		}
	default:
		return navigationcommand.Description{}, false
	}
	// A different native menu or an intervening command (including A→B→A)
	// cannot reuse a scope. Hash the ordered descriptions because native
	// choices are delivered by index and label.
	scope := cmdkernel.Key([]any{opening.Frame, target, opening.MenuToken, opening.Admission, opening.Sequence, items})
	return navigationcommand.Description{Scope: scope, Items: items}, true
}
func EnabledItem(items []navigationview.MenuItem, key string) bool {
	return slices.ContainsFunc(items, func(item navigationview.MenuItem) bool {
		return !item.Disabled && (item.Key == key && len(item.Children) == 0 && !item.Separator || EnabledItem(item.Children, key))
	})
}

// Choice handles only a menu leaf or a button explicitly offered by the
// same row. The host owns frame validation and its private request table.
type Choice struct {
	Kind                  navigationview.ActionKind
	Source, Scope, Target string
}

func (c Choice) FromMenu() bool { return c.Kind == navigationview.SidebarMenu && c.Source == "menu" }
func (c Choice) Matches(menu navigationcommand.Description, valid func() bool) bool {
	return c.FromMenu() && c.Scope != "" && menu.Scope == c.Scope && valid() && EnabledItem(menu.Items, c.Target)
}
func (c Choice) Quick(resolve func() (Row, bool), controls func(Row) []QuickAction) (QuickAction, bool) {
	if c.Kind == navigationview.SidebarQuick && c.Source == "button" {
		if row, ok := resolve(); ok && !row.Header && !row.Folder {
			for _, quick := range controls(row) {
				if quick.View.Key == c.Target {
					return quick, true
				}
			}
		}
	}
	return QuickAction{}, false
}
