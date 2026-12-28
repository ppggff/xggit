package app

// Cross-feature coordination. Bind divider values to the active tab layout or the application
// settings.

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/presentation"
	"xggit/internal/pagekind"
)

func (a *App) layoutSize(panel string, p *page) float32 {
	return a.paneSizes(p).Size(panel)
}

func (a *App) paneSizes(p *page) presentation.PaneSizes {
	v := presentation.PaneSizes{Sidebar: a.prefs.Sidebar, History: a.prefs.History, Files: a.prefs.Files}
	if p != nil {
		tab := a.tabLayouts[p.kind]
		v.CommitInfoHeight, v.PaneSplit, v.DiffSplit = tab.CommitInfoHeight, tab.PaneSplit, tab.DiffSplit
	}
	return v
}

func (a *App) resetTabPlan(p *page) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	if !supportsTabLayout(p) {
		err = fmt.Errorf("当前页面没有可恢复的标签布局")
		return
	}
	before = feature.PresentationSummary{Kind: "tab-layout", Field: string(p.kind)}
	if layout := a.tabLayouts[p.kind]; !tabLayoutEmpty(layout) {
		before.Value = cmdkernel.Key(layout)
	}
	after = feature.PresentationSummary{Kind: "tab-layout", Field: string(p.kind)}
	swap = func() { a.setTabLayout(p.kind, tabLayout{}) }
	return
}

func (a *App) resizePlan(p *page, args presentation.ResizeRequest) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	var parts presentation.Parts
	var size float32
	if p != nil {
		switch args.Panel {
		case "search-results":
			parts.Search = p.kind == pagekind.Search && !p.restoreParked()
			if parts.Search {
				parts.Waiting = p.searchWaiting()
			}
		case "diff-sides":
			parts.Diff = contentAvailable(p) && p.preview == 0 && a.effectiveReadingOptions(p).Layout == 0
		case "commit-info":
			parts.Commit = readingPage(p) && p.info.Info() && p.commit.OID != "" && !p.info.Hidden() && !detailTargetPending(p) && !p.restoreUnfinished()
		}
	}
	if p != nil || !presentation.Shared(args.Panel) {
		size = a.layoutSize(args.Panel, p)
	}
	before, after, err = args.Change(size, parts)
	if err != nil {
		return
	}
	value := after.Size
	switch args.Panel {
	case "search-results":
		layout := a.tabLayouts[p.kind]
		layout.PaneSplit = value
		swap = func() { a.setTabLayout(p.kind, layout) }
	case "diff-sides":
		layout := a.tabLayouts[p.kind]
		layout.DiffSplit = value
		swap = func() { a.setTabLayout(p.kind, layout) }
	case "commit-info":
		layout := a.tabLayouts[p.kind]
		layout.CommitInfoHeight = value
		swap = func() { a.setTabLayout(p.kind, layout) }
	default:
		candidate := a.prefs
		switch args.Panel {
		case "sidebar":
			candidate.Sidebar = value
		case "history":
			candidate.History = value
		case "files":
			candidate.Files = value

		}
		stored = &candidate
		swap = func() { a.prefs = candidate }
	}
	return
}
