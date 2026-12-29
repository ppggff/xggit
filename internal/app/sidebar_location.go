package app

// Cross-feature coordination. Match sidebar targets to displayed history rows and install the
// resolved cursor.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/sidebar"

	"xggit/internal/feature/history"
)

// Preserve sidebar.navigate as one request/record; a reference activation is a
// typed location within that execution, rather than a nested public command.
func (a *App) resolveSidebarLocation(args sidebar.Navigate) (*historyLocationIntent, sidebar.Destination, error) {
	d, err := args.Destination(a.sidebarFront())
	if err != nil || d.Route != sidebar.LocateHistory {
		return nil, d, err
	}
	s := a.current()
	v, err := a.resolveHistoryLocation(history.Plan{Repository: s.repo.Identity(), Page: s.current().ID(), Target: d.Row.Target})
	if err == nil {
		v.sideKey = d.Key
	}
	return v, d, err
}

func (a *App) installSidebarCursor(s *session, key string) {
	p := s.current()
	p.bindSidebarRows(a.cachedSidebarRows(s, nil).List(), key)
}

// The rows are a new projection even if a requested entry is no longer
// visible. In that case keep the old cursor and scroll position.
func (p *page) bindSidebarRows(rows sidebar.RowList, key string) {
	if i := rows.Exact(key); i >= 0 {
		p.installSidebarSelection(rows, i, p.sidebar.WithCursor(key))
		return
	}
	p.sidebarRows = rows
}

func (p *page) installSidebarSelection(rows sidebar.RowList, index int, next sidebar.State) {
	p.sidebarRows = rows
	p.sideReading = p.sideReading.Showing(index)
	p.sidebar = next
}

func (a *App) applyPageSidebarCursor(e *cmdexec.Execution) error {
	v := lifecycleOf(e)
	if !v.originGuard.Matches(a.liveOpenPageGuard(v.owner, v.origin)) {
		return fmt.Errorf("页面目标已变化，请重新选择")
	}
	rows := a.cachedSidebarRows(v.owner, nil).List()
	page := v.owner.current()
	i, next, effect, err := rows.Select(page.sidebar, v.guard.Owner, v.sideKey)
	if err != nil {
		return err
	}
	return e.Kernel.Commit(v.guard, []cmdkernel.Effect{effect}, func() cmdkernel.StateToken {
		page.installSidebarSelection(rows, i, next)
		return a.uiStateToken()
	})
}
