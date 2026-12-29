package app

// Cross-feature coordination. Coordinate visibility between detail, file list, history,
// search records and comparison panels.

import (
	"xggit/internal/feature"
	"xggit/internal/feature/compare"
	"xggit/internal/feature/presentation"
	"xggit/internal/pagekind"
)

func (a *App) panelPlan(p *page, args presentation.PanelRequest) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	if args.Sidebar() {
		candidate := a.prefs
		before, after, candidate.SidebarHidden = args.SidebarChange(a.prefs.SidebarHidden)
		stored = &candidate
		swap = func() { a.installPreferences(candidate) }
		return
	}
	var state presentation.PanelState
	if p != nil && !p.restoreUnfinished() {
		state = presentation.PanelState{Ready: true, DetailsVisible: !p.info.Hidden(), FilesVisible: !p.files.Hidden(), Focused: p.info.Focused(),
			Details: args.Panel == "details" && detailsPanelAvailable(p), History: hasHistory(p), Search: p.Kind() == pagekind.Search, Reading: readingPage(p),
			Commit: p.CommitID() != "", Explicit: args.Panel == "commit-info" && p.comparison().Explicit(), Info: p.info.Info(), Conditions: !p.timeline.ConditionsHidden(), Filters: p.timeline.FiltersOpen(), Records: p.searchPanel.Open()}
	}
	var shown compare.State
	before, after, err = args.PlanPanel(state, func(v feature.PresentationSummary) (feature.PresentationSummary, feature.PresentationSummary, error) {
		var next feature.PresentationSummary
		var e error
		v, next, shown, e = p.comparisonReading().PlanPanel(args.Panel, *args.Visible, v)
		return v, next, e
	})
	if err != nil {
		swap = func() {}
		return
	}
	swap = func() {
		switch args.Panel {
		case "details":
			p.installDetailState(p.info.WithHidden(!*args.Visible))
			p.installDetailState(p.info.WithFocused(false))
		case "files":
			p.installFilesState(p.files.WithHidden(!*args.Visible))
			rememberDetail(p)
		case "conditions":
			p.installTimeline(p.timeline.WithConditionsHidden(!*args.Visible))
		case "filters":
			p.installTimeline(p.timeline.WithFiltersOpen(*args.Visible))
			if !*args.Visible {
				p.installTimeline(p.timeline.WithConditionFocus(""))
			}
		case "search-records":
			p.installSearchPanel(p.searchPanel.Showing(*args.Visible))
		case "commit-info":
			p.installDetailState(p.info.WithInfo(*args.Visible))
		case compare.Metadata, compare.Compact, compare.Items, compare.Between, compare.Shared, compare.OfFile:
			p.installComparisonState(shown)
		}
	}
	return
}
