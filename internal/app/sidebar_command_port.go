package app

// Native mount. Resolve reported menu and toolbar identities within a frame.

import (
	"fmt"
	"xggit/internal/feature/sidebar"

	"xggit/internal/cmdexec"
	"xggit/internal/navigationcommand"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"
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
				out = append(out, action.View)
			}
			return out
		},
	)
}

func sidebarFrameRow(frame sidebarFrame, target navigationcommand.Target) (sideRow, bool) {
	if target.Area != "row" || target.Index < 0 || target.Index >= frame.sidebarRows.Len() {
		return sideRow{}, false
	}
	row := frame.sidebarRows.At(target.Index)
	return row, target.Row == sidebar.RowKey(row)
}

func (a *App) describeSidebarMenu(frame sidebarFrame, target navigationcommand.Target) (navigationcommand.Description, *navigationMenuPlan) {
	if !a.sidebarFrameValid(frame) || a.sidebarProjectionToken(frame.owner) != frame.token {
		return navigationcommand.Description{}, nil
	}
	plan := a.newNavigationMenuPlan(frame.owner)
	m := a.sidebarMenu(plan)
	opener := sidebar.Opening{Frame: frame.token, MenuToken: plan.token, Admission: a.commands.Admission(), Sequence: frame.page.primaryJob.Seq}
	description, ok := m.Describe(opener, target, frame.model, func() (sideRow, bool) { return sidebarFrameRow(frame, target) })
	if !ok {
		return navigationcommand.Description{}, nil
	}
	return description, plan
}

func (a *App) resolveSidebarAction(frame sidebarFrame, action navigationui.Action) (UICommandRequest, error) {
	choice := sidebar.Choice{Kind: action.Kind, Source: action.Source, Target: action.Target, Scope: action.Scope}
	if choice.FromMenu() {
		menu, plan := a.describeSidebarMenu(frame, action.SidebarTarget)
		if choice.Matches(menu, func() bool { return a.navigationMenuValid(plan) }) {
			if req, ok := plan.requests[action.Target]; ok {
				return req, nil
			}
		}
		return UICommandRequest{}, fmt.Errorf("原侧栏菜单已失效")
	}
	quick, ok := choice.Quick(func() (sideRow, bool) { return sidebarFrameRow(frame, action.SidebarTarget) }, func(row sideRow) []sidebar.QuickAction { return a.sidebarQuickActions(frame.owner, row) })
	if !ok {
		return UICommandRequest{}, fmt.Errorf("原侧栏快捷操作已失效")
	}
	page := sidebar.MenuPage{Present: true, Required: menuRequiresPage}
	if page.Needs(quick.Command, quick.Args.Page, quick.Args.Kind, quick.Args.Panel) {
		quick.Args.Page = frame.page.ID()
	}
	return UICommandRequest{Version: UICommandSchema, ID: quick.Command, Arguments: cmdexec.EncodeArgs(quick.Args), Source: "button"}, nil
}

func (a *App) sidebarQuickActions(s *session, row sideRow) []sidebar.QuickAction {
	actions := a.referenceActions(s, s.current()).Quick(row)
	owner := a.repositoryCommandKey(s)
	for i := range actions {
		actions[i].Args.Repository = owner
		if actions[i].Command == "history.locate" && s.pages.Len() > 0 {
			actions[i].Args.Page = s.pages.At(0).ID()
		}
	}
	return actions
}
