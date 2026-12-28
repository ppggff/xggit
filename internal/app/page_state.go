package app

// Cross-feature coordination. Replace the shared page identity, reading target and notice as
// one value.

import (
	"xggit/internal/feature/pages"
	"xggit/internal/operation"

	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// The host owns the live repository handle. This binding and the installed
// value always travel together when the window snapshots a displayed page.
type pageState struct {
	pages.State
	repo *gitread.Repo
}

func (p *page) installPreview(preview int) { p.installPageState(p.WithPreview(preview)) }

func (p *page) installPageState(next pages.State) {
	p.pageState = pageState{State: next, repo: p.repo}
}

// A successful discovery may replace the repository, never the page's
// installed identity or selected content.
func (p *page) bindPageRepository(repo *gitread.Repo) {
	p.pageState = pageState{State: p.State, repo: repo}
}

// The live identity is assigned once, before any feature supplies a default.
func newPageShell(repo *gitread.Repo, title string, kind pagekind.Kind) *page {
	return &page{pageState: pageState{State: pages.NewState(operation.Token(), title, kind), repo: repo}, commandInstance: historyCommandIdentity.Add(1)}
}

// Projections never enter the page roster or acquire a command identity.
func pageProjection(repo *gitread.Repo, state pages.State) *page {
	return &page{pageState: pageState{State: state.WithNotice(""), repo: repo}}
}

func (p *page) frozenReadingPage() *page {
	snapshot := pageProjection(p.repo, p.Detached())
	snapshot.commandInstance, snapshot.loadingSnapshot = p.commandInstance, true
	if p.readingOptions != nil {
		options := *p.readingOptions
		snapshot.readingOptions = &options
	}
	return snapshot
}

// commandIdentity numbers the pages the same way.
func (p *page) commandIdentity() uint64 {
	if p.commandInstance == 0 {
		p.commandInstance = historyCommandIdentity.Add(1)
	}
	return p.commandInstance
}
