package app

// Cross-feature coordination. Bind divider values to the active tab layout or the application
// settings.

import (
	"xggit/internal/feature"
	"xggit/internal/feature/presentation"
	"xggit/internal/feature/workspace"
	"xggit/internal/pagekind"
)

func (a *App) layoutSize(panel string, p *page) float32 {
	return a.paneSizes(p).Size(panel)
}

func (a *App) paneSizes(p *page) presentation.PaneSizes {
	v := presentation.PaneSizes{Sidebar: a.prefs.Sidebar, History: a.prefs.History, Files: a.prefs.Files}
	if p != nil {
		tab := a.tabLayouts[p.Kind()]
		v.CommitInfoHeight, v.PaneSplit, v.DiffSplit = tab.CommitInfoHeight, tab.PaneSplit, tab.DiffSplit
	}
	return v
}

func (a *App) resetTabPlan(p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	var kind pagekind.Kind
	if p != nil {
		kind = p.Kind()
	}
	before, after, err = workspace.ResetLayout(kind, a.tabLayouts[kind])
	if err != nil {
		return
	}
	swap = func() { a.setTabLayout(p.Kind(), tabLayout{}) }
	return
}

func (a *App) resizePlan(p *page, args presentation.ResizeRequest) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	var parts presentation.Parts
	if p != nil {
		switch args.Panel {
		case "search-results":
			parts.Search = p.Kind() == pagekind.Search && !p.restoreParked()
			if parts.Search {
				parts.Waiting = p.searchWaiting()
			}
		case "diff-sides":
			parts.Diff = contentAvailable(p) && p.Preview() == 0 && a.effectiveReadingOptions(p).Layout == 0
		case "commit-info":
			parts.Commit = readingPage(p) && p.info.Info() && p.CommitID() != "" && !p.info.Hidden() && !detailTargetPending(p) && !p.restoreUnfinished()
		}
	}
	next := a.paneSizes(p)
	before, after, err = args.Resize(&next, parts)
	if err != nil {
		return
	}
	if presentation.Shared(args.Panel) {
		layout := a.tabLayouts[p.Kind()]
		layout.PaneSplit, layout.DiffSplit, layout.CommitInfoHeight = next.PaneSplit, next.DiffSplit, next.CommitInfoHeight
		swap = func() { a.setTabLayout(p.Kind(), layout) }
	} else {
		candidate := a.prefs
		candidate.Sidebar, candidate.History, candidate.Files = next.Sidebar, next.History, next.Files
		stored = &candidate
		swap = func() { a.prefs = candidate }
	}
	return
}
