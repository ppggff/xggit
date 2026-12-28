package app

// Cross-feature coordination. Route a list-top request through the current page's registered
// list behavior.

import (
	"xggit/internal/feature"
	"xggit/internal/feature/presentation"

	"xggit/internal/stdwidgets"
)

func (p *page) listAccess() presentation.ListAccess {
	if p == nil {
		return presentation.ListAccess{Missing: true}
	}
	return presentation.ListAccess{Restoring: p.restoreUnfinished(), SearchPending: p.searchWaiting(), Bound: p.behavior().top != nil}
}
func (p *page) pageListTopDisabled() string { return p.listAccess().Disabled() }
func (p *page) pageListTopPlan() (before, after feature.PresentationSummary, swap func(), err error) {
	return p.listAccess().Plan(func() (feature.PresentationSummary, func()) {
		top := p.behavior().top(p)
		return top.at, top.move
	})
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
	return listTop{at: p.todoListValue().Position(), move: func() { p.installCollaborationView(p.collaborationValue().ListAtTop()) }}
}
