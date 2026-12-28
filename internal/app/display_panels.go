package app

// Cross-feature coordination. Coordinate visibility between detail, file list, history,
// search records and comparison panels.

import (
	"fmt"
	"xggit/internal/feature"
	"xggit/internal/feature/compare"
	"xggit/internal/feature/presentation"
	"xggit/internal/pagekind"
)

func (a *App) panelPlan(p *page, args presentation.PanelRequest) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	swap = func() {}
	fail := func(message string) (feature.PresentationSummary, feature.PresentationSummary, func(), *prefs, error) {
		return before, after, swap, nil, fmt.Errorf("%s", message)
	}
	if args.Panel == "sidebar" {
		before = feature.PresentationSummary{Kind: "panel", Field: "sidebar", Visible: !a.prefs.SidebarHidden}
		after = args.Apply(before)
		candidate := a.prefs
		candidate.SidebarHidden = !*args.Visible
		stored = &candidate
		swap = func() { a.installPreferences(candidate) }
		return
	}
	if p == nil || p.restoreUnfinished() {
		return fail("请等待页面恢复完成")
	}
	before = feature.PresentationSummary{Kind: "panel", Field: args.Panel, DetailsVisible: !p.info.Hidden(), FilesVisible: !p.files.Hidden(), Focused: p.info.Focused()}
	var shown compare.State
	listed := args.Panel == compare.Between || args.Panel == compare.Shared || args.Panel == compare.OfFile
	switch args.Panel {
	case "details":
		if !detailsPanelAvailable(p) {
			return fail("当前页面没有可切换的列表和详情")
		}
		before.Visible = !p.info.Hidden()
	case "files":
		before.Visible = !p.files.Hidden()
	case "conditions":
		if !hasHistory(p) {
			return fail("当前页面不支持历史筛选")
		}
		before.Visible = !p.timeline.ConditionsHidden()
	case "filters":
		if !hasHistory(p) {
			return fail("当前页面不支持历史筛选")
		}
		before.Visible = p.timeline.FiltersOpen()
	case "search-records":
		if !hasHistory(p) && p.Kind() != pagekind.Search {
			return fail("当前页面没有搜索输入")
		}
		before.Visible = p.searchPanel.Open()
	case "commit-info":
		if !readingPage(p) || p.CommitID() == "" && !p.comparison().Explicit() {
			return fail("请先选择提交")
		}
		before.Visible = p.info.Info()
	case compare.Metadata, compare.Compact, compare.Items, compare.Between, compare.Shared, compare.OfFile:
		next, err := p.comparisonReading().Showing(args.Panel, *args.Visible)
		if err != nil {
			return fail(err.Error())
		}
		shown = next
		before.Visible = p.compare.Shows(args.Panel)
		if listed {
			before = p.compare.Describe(before)
		}
	default:
		return fail("当前页面不支持此面板")
	}
	after = args.Apply(before)
	if listed {
		after = shown.Describe(after)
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
