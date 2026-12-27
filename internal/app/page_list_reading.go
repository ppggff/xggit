package app

// Cross-feature coordination. Route a list-top request through the current page's registered
// list behavior.

import (
	"fmt"
	"xggit/internal/feature"
	"xggit/internal/feature/presentation"

	"xggit/internal/stdwidgets"
)

func (p *page) pageListTopDisabled() string {
	if p == nil || p.restoreUnfinished() || p.searchWaiting() {
		return "请等待页面恢复完成"
	}
	if p.behavior().top == nil {
		return "当前页面没有可滚动的列表"
	}
	return ""
}

func (p *page) pageListTopPlan() (before, after feature.PresentationSummary, swap func(), err error) {
	if reason := p.pageListTopDisabled(); reason != "" {
		return before, after, nil, fmt.Errorf("%s", reason)
	}
	top := p.behavior().top(p)
	before, after = presentation.Top(top.at)
	swap = top.move
	return
}

// listTop is the reading position of a page's main list, and how to move that
// list back to its start.
type listTop struct {
	at   feature.PresentationSummary
	move func()
}

func searchTop(p *page) listTop {
	return listTop{at: feature.PresentationSummary{Field: "search", Target: p.searchViewport().Row, Serial: p.search.Version()},
		move: func() { p.installSearchState(p.search.MovedTo(stdwidgets.ListPosition{})) }}
}
func blameTop(p *page) listTop {
	return listTop{at: feature.PresentationSummary{Field: "blame", Target: p.blameViewport().Row, Serial: p.blame.Version()},
		move: func() { p.installBlameState(p.blame.MovedTo(stdwidgets.ListPosition{})) }}
}
func filesTop(p *page) listTop {
	position, _ := p.fileTreeViewport()
	return listTop{at: feature.PresentationSummary{Field: "files", Target: position.Row, Serial: p.files.Place().Version},
		move: func() { p.installFilesState(p.files.MovedTo(stdwidgets.ListPosition{}, "")) }}
}
func todoTop(p *page) listTop {
	todo := p.todoListValue()
	return listTop{at: feature.PresentationSummary{Field: "todo", Size: todo.ListScroll, Serial: todo.FindReveal},
		move: func() {
			v := p.collaborationValue()
			v.ListScroll, v.FindReveal = 0, 0
			p.installCollaborationView(v)
		}}
}
