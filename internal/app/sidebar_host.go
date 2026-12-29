package app

// Cross-feature coordination. Navigation can locate an existing row, open a tag, or read
// another page. Expansion may belong to a file tree.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/files"
	"xggit/internal/feature/sidebar"
)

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
	locate, d, err := a.resolveSidebarLocation(request)
	if err != nil {
		return nil, err
	}
	switch d.Route {
	case sidebar.LocateHistory:
		return coordinateLocationAction[sidebar.Host](a, locate, "locate"), nil
	case sidebar.OpenTag:
		from, opening, owner, err := a.resolveSidebarTag(d)
		if err != nil {
			return nil, err
		}
		return forwardIntent[sidebar.Host](from, opening, owner, "open-tag"), nil
	case sidebar.OpenPage:
		lifecycle, err := a.resolveSidebarPageCreation(d)
		if err != nil {
			return nil, err
		}
		if lifecycle != nil {
			return coordinateRead[sidebar.Host](a, lifecycle), nil
		}
	}
	return a.coordinateSidebar(a.resolveSidebarInteraction(h.owner, h.page, true, request.Direction, request.Target, request.ProjectionToken, nil))
}

func (h sidebarHost) Expand(request sidebar.Expand) (feature.Intent[sidebar.Host], error) {
	a := h.a
	target, err := sidebar.ExpansionFor(request, h.Covered, func(addr cmdexec.Address) (*session, *page, error) {
		return a.commandOwnerPage(addr, func(p *page) bool { return p != nil })
	})
	if err != nil {
		return nil, err
	}
	if target.Files {
		owner, from, intent, err := files.ResolveExpansion(files.Expansion{Page: request.Page, Repository: request.Repository, Tree: request.Tree, Expanded: request.Expanded, TreeChanges: request.TreeChanges, Mode: request.Mode, Recursive: request.Recursive, Target: request.Target, ProjectionToken: request.ProjectionToken}, a.closing, a.fileFolderOwner)
		if err != nil {
			return nil, err
		}
		return forwardIntent[sidebar.Host](from, intent, owner, ""), nil
	}
	return a.coordinateSidebar(a.resolveSidebarInteraction(target.Owner, target.Page, false, "", request.Target, request.ProjectionToken, request.Expanded))
}
