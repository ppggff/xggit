package presentation

import (
	"errors"
	"xggit/internal/feature"
)

type PanelState struct {
	Ready, Details, History, Search, Reading, Commit, Explicit                bool
	DetailsVisible, FilesVisible, Focused, Conditions, Filters, Records, Info bool
}

func (r PanelRequest) Sidebar() bool { return r.Panel == "sidebar" }
func (r PanelRequest) SidebarChange(hidden bool) (feature.PresentationSummary, feature.PresentationSummary, bool) {
	before := feature.PresentationSummary{Kind: "panel", Field: "sidebar", Visible: !hidden}
	return before, r.Apply(before), !*r.Visible
}

func (r PanelRequest) PlanPanel(p PanelState, compared func(feature.PresentationSummary) (feature.PresentationSummary, feature.PresentationSummary, error)) (before, after feature.PresentationSummary, err error) {
	fail := func(message string) (feature.PresentationSummary, feature.PresentationSummary, error) {
		return before, after, errors.New(message)
	}
	if !p.Ready {
		return fail("请等待页面恢复完成")
	}
	before = feature.PresentationSummary{Kind: "panel", Field: r.Panel, DetailsVisible: p.DetailsVisible, FilesVisible: p.FilesVisible, Focused: p.Focused}
	switch r.Panel {
	case "details":
		if !p.Details {
			return fail("当前页面没有可切换的列表和详情")
		}
		before.Visible = p.DetailsVisible
	case "files":
		before.Visible = p.FilesVisible
	case "conditions":
		if !p.History {
			return fail("当前页面不支持历史筛选")
		}
		before.Visible = p.Conditions
	case "filters":
		if !p.History {
			return fail("当前页面不支持历史筛选")
		}
		before.Visible = p.Filters
	case "search-records":
		if !p.History && !p.Search {
			return fail("当前页面没有搜索输入")
		}
		before.Visible = p.Records
	case "commit-info":
		if !p.Reading || !p.Commit && !p.Explicit {
			return fail("请先选择提交")
		}
		before.Visible = p.Info
	default:
		return compared(before)
	}
	return before, r.Apply(before), nil
}
