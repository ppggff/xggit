package app

// Cross-feature coordination. Share a workspace layout by page kind and migrate older
// per-page column choices.

import (
	"xggit/internal/feature/workspace"

	"xggit/internal/feature/blame"
	"xggit/internal/feature/files"
	"xggit/internal/feature/history"
	"xggit/internal/feature/search"
	"xggit/internal/pagekind"
)

type tabLayout = workspace.TabLayout

func (a *App) setTabLayout(kind pagekind.Kind, layout tabLayout) {
	if a.tabLayouts == nil {
		a.tabLayouts = make(map[pagekind.Kind]tabLayout)
	}
	a.tabLayouts[kind] = layout.After(a.tabLayouts[kind])
}

func tabRules() workspace.LayoutRules {
	return workspace.LayoutRules{History: history.RestoreColumns, Files: files.Columns.Restore, Search: search.Columns.Restore, Blame: blame.Columns.Restore}
}
func (a *App) restoreTabLayouts(saved map[pagekind.Kind]tabLayout, active string, sessions []savedSession, closed map[string]savedSession) {
	a.tabLayouts = workspace.RestoreLayouts(tabRules(), saved, active, sessions, closed)
}

func (s savedSession) LayoutEntry() string { return s.EntryID }
func (s savedSession) LayoutPages() (int, []savedPage, []savedPage) {
	return s.Active, s.Pages, s.WorkPages
}
func (s savedSession) WithLayoutPages(pages, work []savedPage) savedSession {
	s.Pages, s.WorkPages = pages, work
	return s
}
func (p savedPage) LegacyLayout() workspace.LegacyLayout {
	v := workspace.LegacyLayout{Kind: p.Kind, TodoSplit: p.Collaboration.Split}
	if p.Reading != nil {
		v.Columns = readLegacyColumnsFields(p.Reading)
	}
	return v
}
func (p savedPage) WithoutLayout() savedPage {
	p.Collaboration.Split = 0
	if p.Reading != nil {
		reading := *p.Reading
		writeLegacyColumnsFields(&reading, workspace.LegacyColumns{})
		p.Reading = &reading
	}
	return p
}
func (v *workspaceState) omitLegacyPageLayouts() {
	if v.TabLayouts != nil {
		v.SourceReadings = workspace.StripLayouts(v.Sessions, v.SourceReadings)
	}
}
