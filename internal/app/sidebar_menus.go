package app

// Native mount. Describe menu actions using their registered commands.

import (
	"slices"
	"sort"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/sidebar"
	"xggit/internal/navigationview"
	"xggit/internal/refname"
)

func (a *App) navigationLayoutMenu(plan *navigationMenuPlan, sidebarToken string) []navigationview.MenuItem {
	args := referenceMenuInput{Repository: a.repositoryCommandKey(plan.owner), ProjectionToken: sidebarToken, Tree: "sidebar", Expanded: cmdexec.Bool(false)}
	collapse := plan.item(a.tr("折叠全部分组和目录"), "tree.expand", args, false, false)
	args.Expanded = cmdexec.Bool(true)
	expand := plan.item(a.tr("展开全部分组和目录"), "tree.expand", args, false, false)
	hide := plan.item(a.tr("收起侧栏"), "layout.panel", referenceMenuInput{Panel: "sidebar", Visible: cmdexec.Bool(false)}, false, false)
	return []navigationview.MenuItem{collapse, expand, {Separator: true}, hide}
}

func (a *App) navigationGroupSortMenu(plan *navigationMenuPlan, group string) []navigationview.MenuItem {
	s := plan.owner
	children := []navigationview.MenuItem{}
	if group == "STASHES" {
		children = append(children, navigationview.MenuItem{Label: a.tr("保持 Git stash 顺序"), Disabled: true})
	} else if choices := sidebar.Choices(group); len(choices) > 0 {
		configured, custom := s.current().sidebar.Order(group)
		custom = custom && slices.Contains(choices, configured.Order)
		label := "恢复默认顺序"
		if sidebar.HoldsReferences(group) {
			label = "跟随顶部默认排序"
		}
		children = append(children, plan.item(a.tr(label), "sidebar.configure", referenceMenuInput{Repository: a.repositoryCommandKey(s), Group: sidebar.GroupID(group), Reset: cmdexec.Bool(true)}, false, !custom), navigationview.MenuItem{Separator: true})
		current := s.current().sidebar.Group(group)
		for _, choice := range choices {
			children = append(children, plan.item(a.tr(choice), "sidebar.configure", referenceMenuInput{Repository: a.repositoryCommandKey(s), Group: sidebar.GroupID(group), Sort: sidebar.OrderID(choice)}, false, current.Order == choice))
		}
		if sidebar.HoldsFolders(group) {
			children = append(children, navigationview.MenuItem{Separator: true}, plan.item(a.tr("文件夹优先"), "sidebar.configure", referenceMenuInput{Repository: a.repositoryCommandKey(s), Group: sidebar.GroupID(group), FoldersFirst: cmdexec.Bool(!current.FoldersFirst)}, false, current.FoldersFirst))
		}
		if sidebar.RanksFavorites(group) {
			children = append(children, navigationview.MenuItem{Separator: true}, plan.item(a.tr("收藏优先"), "sidebar.configure", referenceMenuInput{Repository: a.repositoryCommandKey(s), Group: sidebar.GroupID(group), StarredFirst: cmdexec.Bool(!current.StarredFirst)}, false, current.StarredFirst))
		}
	}
	return children
}

func (a *App) navigationGroupMenu(plan *navigationMenuPlan, row sideRow, layoutMenu []navigationview.MenuItem) []navigationview.MenuItem {
	group := row.Group
	if row.Header {
		group = row.Target
	}
	children := a.navigationGroupSortMenu(plan, group)
	items := []navigationview.MenuItem{{Label: a.tr("分组排序"), Children: children, Disabled: len(children) == 0}, {Separator: true}}
	return append(items, layoutMenu...)
}

func (a *App) navigationScopeMenu(plan *navigationMenuPlan) []navigationview.MenuItem {
	s := plan.owner
	if !plan.page.dynamicReferences() {
		return []navigationview.MenuItem{{Label: a.tr("此页使用固定目标，不改变历史分支范围"), Disabled: true}}
	}
	owner := a.repositoryCommandKey(s)
	items := []navigationview.MenuItem{}
	if s.current().timeline.ReferenceMode() == "all" && s.current().timeline.HiddenCountRefs() == 0 {
		items = append(items, navigationview.MenuItem{Label: a.tr("当前显示全部引用"), Disabled: true})
	}
	for _, group := range []struct {
		values       map[string]bool
		mode, prefix string
	}{{s.current().timeline.Included(), "include", "移出选定范围 · "}, {s.current().timeline.Hidden(), "hide", "取消隐藏 · "}} {
		var names []string
		for name := range group.values {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			items = append(items, plan.item(a.tr(group.prefix)+a.tr(refname.KindLabel(name))+" · "+refname.Label(name), "history.scope", referenceMenuInput{Repository: owner, Mode: group.mode, Target: name, Enabled: cmdexec.Bool(false)}, false, false))
		}
	}
	return append(items, navigationview.MenuItem{Separator: true}, plan.item(a.tr("恢复全部引用"), "history.scope", referenceMenuInput{Repository: owner, Mode: "all"}, s.current().timeline.ReferenceMode() == "all" && s.current().timeline.HiddenCountRefs() == 0, false))
}
