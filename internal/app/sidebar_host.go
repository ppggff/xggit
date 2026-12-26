package app

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/sidebar"
)

// Cross-feature coordination. Navigation can locate an existing row,
// open a tag, or read another page. Expansion may belong to a file tree.
type sidebarHost struct{ repositoryHost }

func (t availabilityContext) sidebarHost() sidebar.Host { return sidebarHost{t.repositoryHost()} }

func (h sidebarHost) Guard() cmdkernel.Guard  { return h.a.liveOpenPageGuard(h.owner, h.page) }
func (h sidebarHost) Sidebar() sidebar.State  { return h.page.sidebar }
func (h sidebarHost) Install(v sidebar.State) { h.page.sidebar = v }
func (h sidebarHost) Settle() {
	h.a.captureSessions()
	h.a.save()
}

func (h sidebarHost) Covered() bool { return h.a.workspaceModalOpen() }

func (h sidebarHost) Navigate(request sidebar.Navigate) (feature.Intent[sidebar.Host], error) {
	a := h.a
	args := cmdexec.Args{Page: request.Page, Repository: request.Repository, Direction: request.Direction, Target: request.Target, ProjectionToken: request.ProjectionToken}
	if err := a.validateSidebarNavigation(args); err != nil {
		return nil, err
	}
	locate, err := a.resolveSidebarLocation(args)
	if err != nil {
		return nil, err
	}
	if locate != nil {
		return coordinateLocationAction[sidebar.Host](a, locate, "locate"), nil
	}
	from, opening, owner, err := a.resolveSidebarTag(args)
	if err != nil {
		return nil, err
	}
	if opening != nil {
		return forwardIntent[sidebar.Host](from, opening, owner, "open-tag"), nil
	}
	lifecycle, err := a.resolveSidebarPageCreation(args)
	if err != nil {
		return nil, err
	}
	if lifecycle != nil {
		return coordinateRead[sidebar.Host](a, lifecycle), nil
	}
	return a.coordinateSidebar(a.resolveSidebarInteraction(h.owner, h.page, true, request.Direction, request.Target, request.ProjectionToken, nil))
}

func (h sidebarHost) Expand(request sidebar.Expand) (feature.Intent[sidebar.Host], error) {
	a := h.a
	args := cmdexec.Args{Page: request.Page, Repository: request.Repository, Tree: request.Tree, Expanded: request.Expanded, TreeChanges: request.TreeChanges, Mode: request.Mode, Recursive: request.Recursive, Target: request.Target, ProjectionToken: request.ProjectionToken}
	if request.Tree == "files" {
		owner, from, intent, err := a.resolveFileFolders(args)
		if err != nil {
			return nil, err
		}
		return forwardIntent[sidebar.Host](from, intent, owner, ""), nil
	}
	if h.Covered() {
		return nil, fmt.Errorf("请先关闭当前面板")
	}
	s, p, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
	if err != nil {
		return nil, err
	}
	if err = request.CheckScope(); err != nil {
		return nil, err
	}
	return a.coordinateSidebar(a.resolveSidebarInteraction(s, p, false, "", request.Target, request.ProjectionToken, request.Expanded))
}
