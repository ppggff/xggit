package app

// Native mount. Resolve reported menu and toolbar identities within a frame.

import (
	"fmt"
	"slices"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/navigationcommand"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"
	"xggit/internal/refname"
)

// The port provides detached descriptions. Core receives a separate report
// for a choice and validates the owner and the opening scope before execution.
func (a *App) bindSidebarCommands(frame sidebarFrame) navigationcommand.Sidebar {
	return navigationcommand.BindSidebar(
		func(target navigationcommand.Target) navigationcommand.Description {
			menu, _ := a.describeSidebarMenu(frame, target)
			return menu
		},
		func(target navigationcommand.Target) []navigationview.QuickAction {
			row, ok := sidebarFrameRow(frame, target)
			if !ok || row.Header || row.Folder || !a.sidebarFrameValid(frame) {
				return nil
			}
			actions := a.sidebarQuickActions(frame.owner, row)
			out := make([]navigationview.QuickAction, 0, len(actions))
			for _, action := range actions {
				out = append(out, action.view)
			}
			return out
		},
	)
}

func sidebarFrameRow(frame sidebarFrame, target navigationcommand.Target) (sideRow, bool) {
	if target.Area != "row" || target.Index < 0 || target.Index >= len(frame.sidebarRows) {
		return sideRow{}, false
	}
	row := frame.sidebarRows[target.Index]
	return row, target.Row == sidebarRowKey(row)
}

func (a *App) describeSidebarMenu(frame sidebarFrame, target navigationcommand.Target) (navigationcommand.Description, *navigationMenuPlan) {
	if !a.sidebarFrameValid(frame) || a.sidebarProjectionToken(frame.owner) != frame.token {
		return navigationcommand.Description{}, nil
	}
	plan := a.newNavigationMenuPlan(frame.owner)
	var items []navigationview.MenuItem
	switch target.Area {
	case "layout":
		items = a.navigationLayoutMenu(plan, frame.token)
	case "scope":
		items = a.navigationScopeMenu(plan)
	case "options":
		v := frame.model.Values().Sidebar
		owner := a.repositoryCommandKey(frame.owner)
		sorts := make([]navigationview.MenuItem, 0, len(v.Sorts)+2)
		for _, choice := range v.Sorts {
			args := referenceMenuInput{Repository: owner, Sort: choice.ID}
			sorts = append(sorts, plan.item(choice.Label, "sidebar.configure", args, false, choice.ID == v.Sort))
		}
		sorts = append(sorts, navigationview.MenuItem{Separator: true},
			plan.item(a.tr("文件夹优先"), "sidebar.configure", referenceMenuInput{Repository: owner, FoldersFirst: cmdexec.Bool(!v.FoldersFirst)}, false, v.FoldersFirst))
		modes := make([]navigationview.MenuItem, 0, len(v.Modes))
		for _, choice := range v.Modes {
			args := referenceMenuInput{Repository: owner, Mode: choice.ID}
			modes = append(modes, plan.item(choice.Label, "sidebar.configure", args, false, choice.ID == v.Mode))
		}
		items = []navigationview.MenuItem{{Label: frame.model.Text("默认引用排序"), Children: sorts}, {Label: frame.model.Text("侧栏显示"), Children: modes}}
	case "row":
		row, ok := sidebarFrameRow(frame, target)
		if !ok {
			return navigationcommand.Description{}, nil
		}
		if row.Header || row.Folder {
			items = a.navigationGroupMenu(plan, row, a.navigationLayoutMenu(plan, frame.token))
		} else {
			items = a.navigationReferenceMenu(plan, row)
		}
	default:
		return navigationcommand.Description{}, nil
	}
	// A different native menu or an intervening command (including A→B→A)
	// cannot reuse a scope. Hash the ordered descriptions because native
	// choices are delivered by index and label.
	scope := cmdkernel.Key([]any{frame.token, target, plan.token, a.commands.Admission(), frame.page.primaryJob.Seq, items})
	return navigationcommand.Description{Scope: scope, Items: items}, plan
}

func enabledSidebarMenuItem(items []navigationview.MenuItem, key string) bool {
	return slices.ContainsFunc(items, func(item navigationview.MenuItem) bool {
		return !item.Disabled && (item.Key == key && len(item.Children) == 0 && !item.Separator || enabledSidebarMenuItem(item.Children, key))
	})
}

func (a *App) resolveSidebarAction(frame sidebarFrame, action navigationui.Action) (UICommandRequest, error) {
	if action.Kind == navigationview.SidebarMenu && action.Source == "menu" {
		menu, plan := a.describeSidebarMenu(frame, action.SidebarTarget)
		if action.Scope != "" && menu.Scope == action.Scope && a.navigationMenuValid(plan) && enabledSidebarMenuItem(menu.Items, action.Target) {
			if req, ok := plan.requests[action.Target]; ok {
				return req, nil
			}
		}
		return UICommandRequest{}, fmt.Errorf("原侧栏菜单已失效")
	}
	if action.Kind == navigationview.SidebarQuick && action.Source == "button" {
		row, ok := sidebarFrameRow(frame, action.SidebarTarget)
		if ok && !row.Header && !row.Folder {
			for _, quick := range a.sidebarQuickActions(frame.owner, row) {
				if quick.view.Key == action.Target {
					if d, found := findCommand(quick.command); found && quick.args.Page == "" && commandNeedsPage(d, commandInput{Kind: quick.args.Kind, Panel: quick.args.Panel}) {
						quick.args.Page = frame.page.ID()
					}
					return UICommandRequest{Version: UICommandSchema, ID: quick.command, Arguments: cmdexec.EncodeArgs(quick.args), Source: "button"}, nil
				}
			}
		}
	}
	return UICommandRequest{}, fmt.Errorf("原侧栏快捷操作已失效")
}

type sidebarQuickAction struct {
	view    navigationview.QuickAction
	command string
	args    referenceMenuInput
}

func (a *App) sidebarQuickActions(s *session, row sideRow) []sidebarQuickAction {
	owner := a.repositoryCommandKey(s)
	var actions []sidebarQuickAction
	add := func(slot navigationview.SidebarSlot, text, label, id string, args referenceMenuInput) {
		key := id + ":" + args.Mode + ":" + text
		actions = append(actions, sidebarQuickAction{navigationview.QuickAction{Key: key, Text: text, Label: a.tr(label), Slot: slot}, id, args})
	}
	if s.current().dynamicReferences() && refname.IsReference(row.Kind) && refname.HasHistory(s.refs, row.Target) {
		mark := "＋"
		if s.current().timeline.Includes(row.Target) {
			mark = "✓"
		}
		add(navigationview.SidebarSelection, mark, "加入/移出历史范围", "history.scope", referenceMenuInput{Repository: owner, Mode: "include", Target: row.Target, Enabled: cmdexec.Bool(!s.current().timeline.Includes(row.Target))})
		hidden := s.current().timeline.Excludes(row.Target)
		mark, label := "eye", "隐藏此引用"
		if hidden {
			mark, label = "eye-off", "恢复此引用"
		}
		add(navigationview.SidebarVisibility, mark, label, "history.scope", referenceMenuInput{Repository: owner, Mode: "hide", Target: row.Target, Enabled: cmdexec.Bool(!hidden)})
	}
	if row.Kind == "worktree" {
		args := referenceMenuInput{Repository: owner, Target: row.Target, Worktree: s.repo.Path}
		if s.pages.Len() > 0 {
			args.Page = s.pages.At(0).ID()
		}
		mark := "＋"
		if row.Marker(s.repo.Path, s.repo.Branch) == "当前" {
			mark = "✓"
		}
		add(navigationview.SidebarSelection, mark, "定位此工作区的 HEAD，不切换工作区", "history.locate", args)
	} else if row.Target != "" && row.Kind != "submodule" {
		mark := "☆"
		starred := a.isStarred(s, row)
		if starred {
			mark = "★"
		}
		label := strings.TrimPrefix(row.Label, "★ ")
		if refname.IsReference(row.Kind) {
			label = refname.Label(row.Target)
		}
		add(navigationview.SidebarFavorite, mark, "收藏 / 取消收藏", "favorite.set", referenceMenuInput{Repository: owner, Kind: row.Kind, Target: row.Target, Path: row.Path, Name: label, Enabled: cmdexec.Bool(!starred)})
	}
	return actions
}
