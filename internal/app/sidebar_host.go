package app

import (
	"xggit/internal/cmdkernel"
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
