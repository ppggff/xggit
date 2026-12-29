package sidebar

import (
	"slices"
	"sort"
	"xggit/internal/cmdexec"
	"xggit/internal/navigationview"
	"xggit/internal/refname"
)

func (m MenuBuilder) Layout(sidebarToken string) []navigationview.MenuItem {
	args := MenuInput{ProjectionToken: sidebarToken, Tree: "sidebar", Expanded: cmdexec.Bool(false)}
	collapse := m.Item(m.Text("折叠全部分组和目录"), "tree.expand", args, false, false)
	args.Expanded = cmdexec.Bool(true)
	expand := m.Item(m.Text("展开全部分组和目录"), "tree.expand", args, false, false)
	hide := m.Item(m.Text("收起侧栏"), "layout.panel", MenuInput{Panel: "sidebar", Visible: cmdexec.Bool(false)}, false, false)
	return []navigationview.MenuItem{collapse, expand, {Separator: true}, hide}
}

func (m MenuBuilder) GroupSort(group string) []navigationview.MenuItem {
	children := []navigationview.MenuItem{}
	if group == "STASHES" {
		children = append(children, navigationview.MenuItem{Label: m.Text("保持 Git stash 顺序"), Disabled: true})
	} else if choices := Choices(group); len(choices) > 0 {
		configured, custom := m.Order(group)
		custom = custom && slices.Contains(choices, configured.Order)
		label := "恢复默认顺序"
		if HoldsReferences(group) {
			label = "跟随顶部默认排序"
		}
		children = append(children, m.Item(m.Text(label), "sidebar.configure", MenuInput{Group: GroupID(group), Reset: cmdexec.Bool(true)}, false, !custom), navigationview.MenuItem{Separator: true})
		current := m.GroupOrder(group)
		for _, choice := range choices {
			children = append(children, m.Item(m.Text(choice), "sidebar.configure", MenuInput{Group: GroupID(group), Sort: OrderID(choice)}, false, current.Order == choice))
		}
		if HoldsFolders(group) {
			children = append(children, navigationview.MenuItem{Separator: true}, m.Item(m.Text("文件夹优先"), "sidebar.configure", MenuInput{Group: GroupID(group), FoldersFirst: cmdexec.Bool(!current.FoldersFirst)}, false, current.FoldersFirst))
		}
		if RanksFavorites(group) {
			children = append(children, navigationview.MenuItem{Separator: true}, m.Item(m.Text("收藏优先"), "sidebar.configure", MenuInput{Group: GroupID(group), StarredFirst: cmdexec.Bool(!current.StarredFirst)}, false, current.StarredFirst))
		}
	}
	return children
}

func (m MenuBuilder) Group(row Row, layoutMenu []navigationview.MenuItem) []navigationview.MenuItem {
	group := row.Group
	if row.Header {
		group = row.Target
	}
	children := m.GroupSort(group)
	items := []navigationview.MenuItem{{Label: m.Text("分组排序"), Children: children, Disabled: len(children) == 0}, {Separator: true}}
	return append(items, layoutMenu...)
}

func (m MenuBuilder) Scope() []navigationview.MenuItem {
	if m.Fixed {
		return []navigationview.MenuItem{{Label: m.Text("此页使用固定目标，不改变历史分支范围"), Disabled: true}}
	}
	items := []navigationview.MenuItem{}
	if m.ReferenceMode == "all" && m.HiddenCount == 0 {
		items = append(items, navigationview.MenuItem{Label: m.Text("当前显示全部引用"), Disabled: true})
	}
	included, hidden := m.ScopeValues()
	for _, group := range []struct {
		values       map[string]bool
		mode, prefix string
	}{{included, "include", "移出选定范围 · "}, {hidden, "hide", "取消隐藏 · "}} {
		var names []string
		for name := range group.values {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			items = append(items, m.Item(m.Text(group.prefix)+m.Text(refname.KindLabel(name))+" · "+refname.Label(name), "history.scope", MenuInput{Mode: group.mode, Target: name, Enabled: cmdexec.Bool(false)}, false, false))
		}
	}
	return append(items, navigationview.MenuItem{Separator: true}, m.Item(m.Text("恢复全部引用"), "history.scope", MenuInput{Mode: "all"}, m.ReferenceMode == "all" && m.HiddenCount == 0, false))
}
