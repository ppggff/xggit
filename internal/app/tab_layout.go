package app

// Cross-feature coordination. Share a workspace layout by page kind and migrate older
// per-page column choices.

import (
	"maps"
	"slices"

	"xggit/internal/feature/blame"
	"xggit/internal/feature/files"
	"xggit/internal/feature/history"
	"xggit/internal/feature/search"
	"xggit/internal/pagekind"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

// A layout belongs to a page kind in the application workspace. A page only
// supplies the kind and command target. Its selection and viewport stay local.
type tabLayout struct {
	Primary, Files       ui.TableLayout `json:",omitzero"`
	DiffSplit, PaneSplit float32        `json:",omitempty"`
	CommitInfoHeight     float32        `json:",omitempty"`
	revision             uint64
}

func (a *App) setTabLayout(kind pagekind.Kind, layout tabLayout) {
	if a.tabLayouts == nil {
		a.tabLayouts = make(map[pagekind.Kind]tabLayout)
	}
	layout.revision = a.tabLayouts[kind].revision + 1
	a.tabLayouts[kind] = layout
}

func tabColumnsEmpty(layout ui.TableLayout) bool {
	return len(layout.Order) == 0 && len(layout.Widths) == 0
}

func (a *App) restoreTabLayouts(saved map[pagekind.Kind]tabLayout, active string, sessions []savedSession, closed map[string]savedSession) {
	a.tabLayouts = make(map[pagekind.Kind]tabLayout)
	if saved != nil {
		for kind, layout := range saved {
			if layout = normalizeTabLayout(kind, layout, 1, 1); !tabLayoutEmpty(layout) {
				a.tabLayouts[kind] = layout
			}
		}
		return
	}
	// Prefer a customized setting from the active tab, then other tabs in
	// that repository, then other repositories in their saved order.
	for _, s := range sessions {
		if active == s.Path || active != "" && (active == s.SourceID || active == s.EntryID) {
			a.importSessionTabLayouts(s)
			break
		}
	}
	for _, s := range sessions {
		a.importSessionTabLayouts(s)
	}
	for _, key := range slices.Sorted(maps.Keys(closed)) {
		a.importSessionTabLayouts(closed[key])
	}
}

func (a *App) importSessionTabLayouts(s savedSession) {
	if s.Active >= 0 && s.Active < len(s.Pages) {
		a.importTabLayout(s.Pages[s.Active])
	}
	for _, p := range s.Pages {
		a.importTabLayout(p)
	}
	for _, p := range s.WorkPages {
		a.importTabLayout(p)
	}
}

func (a *App) importTabLayout(p savedPage) {
	reading, layout := p.Reading, tabLayout{}
	var primaryVersion, filesVersion int
	if reading != nil {
		layout.Files, filesVersion = reading.FilesColumns, reading.FilesColumnVersion
		layout.DiffSplit = reading.DiffSplitPercent
		switch p.Kind.Traits().List {
		case pagekind.Matches:
			layout.Primary, primaryVersion = reading.MatchesColumns, reading.MatchesColumnVersion
			if reading.SearchSplit != 60 {
				layout.PaneSplit = reading.SearchSplit
			}
		case pagekind.Lines:
			layout.Primary, primaryVersion = reading.BlameColumns, reading.BlameColumnVersion
		default:
			layout.Primary, primaryVersion = reading.Columns, reading.HistoryColumnVersion
		}
	}
	if p.Kind == pagekind.Todo {
		layout.PaneSplit = p.Collaboration.Split
	}
	layout = normalizeTabLayout(p.Kind, layout, primaryVersion, filesVersion)
	current := a.tabLayouts[p.Kind]
	if tabColumnsEmpty(current.Primary) {
		current.Primary = layout.Primary
	}
	if tabColumnsEmpty(current.Files) {
		current.Files = layout.Files
	}
	if current.DiffSplit == 0 {
		current.DiffSplit = layout.DiffSplit
	}
	if current.PaneSplit == 0 {
		current.PaneSplit = layout.PaneSplit
	}
	if !tabLayoutEmpty(current) {
		a.tabLayouts[p.Kind] = current
	}
}

func tabLayoutEmpty(v tabLayout) bool {
	return tabColumnsEmpty(v.Primary) && tabColumnsEmpty(v.Files) && v.DiffSplit == 0 && v.PaneSplit == 0 && v.CommitInfoHeight == 0
}

func supportsTabLayout(p *page) bool {
	if p == nil {
		return false
	}
	t := p.kind.Traits()
	return t.Reading || t.List != pagekind.NoList || t.HasPaneSplit()
}

func normalizeTabLayout(kind pagekind.Kind, saved tabLayout, primaryVersion, filesVersion int) tabLayout {
	var layout tabLayout
	t := kind.Traits()
	if t.Reading {
		layout.Files = ui.TableLayout(files.Columns.Restore(tablecolumns.Columns(saved.Files), filesVersion))
		if saved.CommitInfoHeight >= 100 && saved.CommitInfoHeight <= 10000 {
			layout.CommitInfoHeight = saved.CommitInfoHeight
		}
		if saved.DiffSplit > 0 && saved.DiffSplit < 100 {
			layout.DiffSplit = saved.DiffSplit
		}
	}
	if t.HasPaneSplit() && saved.PaneSplit >= t.SplitMin && saved.PaneSplit <= t.SplitMax {
		layout.PaneSplit = saved.PaneSplit
	}
	switch t.List {
	case pagekind.Commits:
		layout.Primary = ui.TableLayout(history.RestoreColumns(tablecolumns.Columns(saved.Primary), primaryVersion))
	case pagekind.Matches:
		layout.Primary = ui.TableLayout(search.Columns.Restore(tablecolumns.Columns(saved.Primary), primaryVersion))
	case pagekind.Lines:
		layout.Primary = ui.TableLayout(blame.Columns.Restore(tablecolumns.Columns(saved.Primary), primaryVersion))
	}
	if tabColumnsEmpty(layout.Primary) {
		layout.Primary = ui.TableLayout{}
	}
	if tabColumnsEmpty(layout.Files) {
		layout.Files = ui.TableLayout{}
	}
	return layout
}

// Dormant pages may still carry their original reading snapshots. Strip old
// layout fields from the saved copies only, leaving restore/undo inputs intact.
func (v *workspaceState) omitLegacyPageLayouts() {
	if v.TabLayouts == nil {
		return
	}
	for i, session := range v.Sessions {
		v.Sessions[i] = withoutLegacyPageLayouts(session)
	}
	v.SourceReadings = maps.Clone(v.SourceReadings)
	for key, session := range v.SourceReadings {
		v.SourceReadings[key] = withoutLegacyPageLayouts(session)
	}
}

func withoutLegacyPageLayouts(session savedSession) savedSession {
	session.Pages = pagesWithoutLegacyLayouts(session.Pages)
	session.WorkPages = pagesWithoutLegacyLayouts(session.WorkPages)
	return session
}

func pagesWithoutLegacyLayouts(pages []savedPage) []savedPage {
	pages = slices.Clone(pages)
	for i := range pages {
		p := &pages[i]
		p.Collaboration.Split = 0
		if p.Reading != nil {
			reading := *p.Reading
			reading.Columns, reading.FilesColumns = ui.TableLayout{}, ui.TableLayout{}
			reading.BlameColumns, reading.MatchesColumns = ui.TableLayout{}, ui.TableLayout{}
			reading.HistoryColumnVersion, reading.FilesColumnVersion = 0, 0
			reading.BlameColumnVersion, reading.MatchesColumnVersion = 0, 0
			reading.DiffSplitPercent, reading.SearchSplit = 0, 0
			p.Reading = &reading
		}
	}
	return pages
}
