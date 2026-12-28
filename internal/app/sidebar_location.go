package app

// Cross-feature coordination. Match sidebar targets to displayed history rows and install the
// resolved cursor.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/sidebar"

	"xggit/internal/feature/history"
	"xggit/internal/refname"
)

func sidebarLocationRow(r sideRow) bool {
	return !r.Header && !r.Folder && (r.Kind == "branch" || r.Kind == "remote" || r.Kind == "tag" || r.Kind == "commit")
}

// Preserve sidebar.navigate as one request/record; a reference activation is a
// typed location within that execution, rather than a nested public command.
func (a *App) resolveSidebarLocation(args sidebar.Navigate) (*historyLocationIntent, error) {
	if args.Direction != "activate" {
		return nil, nil
	}
	if err := a.validateSidebarNavigation(args); err != nil {
		return nil, err
	}
	s := a.current()
	key := args.Target
	if key == "" {
		key = s.current().sidebar.Cursor()
	}
	rows, _ := a.sidebarRowsSnapshot(s)
	for _, r := range rows {
		if sidebarRowKey(r) != key {
			continue
		}
		if !sidebarLocationRow(r) || r.Kind == "tag" && !refname.HasHistory(s.refs, r.Target) {
			return nil, nil
		}
		v, err := a.resolveHistoryLocation(history.Plan{Repository: s.repo.Identity(), Page: s.current().ID(), Target: r.Target})
		if err == nil {
			v.sideKey = key
		}
		return v, err
	}
	return nil, fmt.Errorf("侧栏条目已不可见，请重新选择")
}

func (a *App) installSidebarCursor(s *session, key string) {
	p := s.current()
	p.bindSidebarRows(a.sideRows(s), key)
}

// The rows are a new projection even if a requested entry is no longer
// visible. In that case keep the old cursor and scroll position.
func (p *page) bindSidebarRows(rows []sideRow, key string) {
	for i, r := range rows {
		if sidebarRowKey(r) == key {
			p.installSidebarSelection(rows, i, p.sidebar.WithCursor(key))
			return
		}
	}
	p.sidebarRows = rows
}

func (p *page) installSidebarSelection(rows []sideRow, index int, next sidebar.State) {
	p.sidebarRows = rows
	p.sideReading = p.sideReading.Showing(index)
	p.sidebar = next
}

func (a *App) applyPageSidebarCursor(e *cmdexec.Execution) error {
	v := lifecycleOf(e)
	if !v.originGuard.Matches(a.liveOpenPageGuard(v.owner, v.origin)) {
		return fmt.Errorf("页面目标已变化，请重新选择")
	}
	rows, _ := a.sidebarRowsSnapshot(v.owner)
	for i, row := range rows {
		if sidebarRowKey(row) != v.sideKey {
			continue
		}
		page := v.owner.current()
		next, effect := page.sidebar.SelectCursor(v.guard.Owner, v.sideKey)
		return e.Kernel.Commit(v.guard, []cmdkernel.Effect{effect}, func() cmdkernel.StateToken {
			page.installSidebarSelection(rows, i, next)
			return a.uiStateToken()
		})
	}
	return fmt.Errorf("页面目标已变化，请重新选择")
}
