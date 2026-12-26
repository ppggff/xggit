package app

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/refname"
)

func sidebarLocationRow(r sideRow) bool {
	return !r.Header && !r.Folder && (r.Kind == "branch" || r.Kind == "remote" || r.Kind == "tag" || r.Kind == "commit")
}

// Preserve sidebar.navigate as one request/record; a reference activation is a
// typed location within that execution, rather than a nested public command.
func (a *App) resolveSidebarLocation(args cmdexec.Args) (*historyLocationIntent, error) {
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
		v, err := a.resolveHistoryLocation(cmdexec.Args{Repository: s.repo.Identity(), Page: s.current().id, Target: r.Target})
		if err == nil {
			v.sideKey = key
		}
		return v, err
	}
	return nil, fmt.Errorf("侧栏条目已不可见，请重新选择")
}

func (a *App) installSidebarCursor(s *session, key string) {
	p := s.current()
	p.sidebarRows = a.sideRows(s)
	for i, r := range p.sidebarRows {
		if sidebarRowKey(r) == key {
			p.sideReading = p.sideReading.Showing(i)
			p.sidebar = p.sidebar.WithCursor(key)
			break
		}
	}
}
