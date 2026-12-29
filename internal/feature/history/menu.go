package history

import (
	"strconv"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
	"xggit/internal/navigationview"
	"xggit/internal/refname"
)

func MenuValues(items []navigationview.MenuItem) []historyview.MenuItem {
	out := make([]historyview.MenuItem, len(items))
	for i, item := range items {
		out[i] = historyview.MenuItem{Key: item.Key, Label: item.Label, Disabled: item.Disabled, Checked: item.Checked, Separator: item.Separator, Children: MenuValues(item.Children)}
	}
	return out
}

// ColumnItems resolves only the requested branch of the menu. The binders
// record live command addresses in the current frame and are never retained.
func ColumnItems(request historycommand.MenuRequest, model historyview.Snapshot, tr func(string) string,
	references func() []refname.Badge,
	reference func(refname.Badge) []navigationview.MenuItem,
	row func([]refname.Badge) ([]historyview.MenuItem, []historyview.MenuItem),
	graph func(int) historyview.MenuItem,
) ([]historyview.MenuItem, string) {
	if request.Column != "reference" && request.Reference != "" {
		return nil, "未知引用菜单目标"
	}
	if request.Column != "reference" && request.Column != "graph" && request.Column != "subject" && request.Column != "author" && request.Column != "date" && request.Column != "id" {
		return nil, "未知历史列"
	}
	badges := references()
	var items []historyview.MenuItem
	if request.Column == "reference" {
		for _, badge := range badges {
			if request.Reference == "" || request.Reference == badge.Key() {
				children := MenuValues(reference(badge))
				if request.Reference != "" {
					items = children
					break
				}
				items = append(items, historyview.MenuItem{Label: badge.Text(), Children: children})
			}
		}
		if len(items) == 0 {
			return nil, "原引用目标已变化"
		}
	} else {
		normal, author := row(badges)
		values := model.Values()
		items = normal
		if request.Column == "author" {
			items = author
		}
		if request.Column == "graph" {
			spacing := graph(values.GraphLaneSpacing)
			columns := historyview.MenuItem{Key: historyview.HistoryColumnsMenuKey, Label: tr("拖动调整列宽")}
			items = append([]historyview.MenuItem{spacing, columns, {Separator: true}}, items...)
		}
		items = append(items, values.TableMenu...)
	}

	return items, ""
}

// MenuScope retains only the enabled choices shown on the original frame.
type MenuScope struct {
	token, selection string
	keys             map[string]bool
}

func OfferMenu(token, selection string, items []historyview.MenuItem) MenuScope {
	keys := map[string]bool{}
	var collect func([]historyview.MenuItem)
	collect = func(items []historyview.MenuItem) {
		for _, item := range items {
			if !item.Disabled && item.Key != "" && item.Key != historyview.HistoryColumnsMenuKey {
				keys[item.Key] = item.InputValue != ""
			}
			collect(item.Children)
		}
	}
	collect(items)

	return MenuScope{token: token, selection: selection, keys: keys}
}
func (s MenuScope) Entry(key string) (input, permitted bool) {
	input, permitted = s.keys[key]
	return input, permitted
}
func (s MenuScope) Matches(token string, selection func() string) bool {
	return s.token == token && s.selection == selection()
}

// ResolveChoice accepts a value only for the graph spacing input. Other
// entries must refer to a request that was registered when the menu opened.
func ResolveChoice(choice historycommand.MenuChoice, input, ok bool, tr func(string) string) (string, historycommand.Result) {
	if input && choice.Key == historyview.GraphSpacingInputKey {
		spacing, err := GraphSpacing(choice.Value, tr)
		if err != nil {
			return "", historycommand.Result{Status: "rejected", Error: err.Error(), Scope: choice.Scope}
		}
		return strconv.Itoa(spacing), historycommand.Result{}
	} else if choice.Value != "" {
		ok = false
	}
	if !ok {
		return "", historycommand.Result{Status: "rejected", Error: "历史菜单缺少正式命令"}
	}

	return "", historycommand.Result{}
}
