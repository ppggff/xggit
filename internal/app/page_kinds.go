package app

// Registration. Map each page kind to its view, readiness, saved target and read entry
// points.

import (
	"context"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/history"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/pages"

	"github.com/egoist/mygo/ui"

	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// pageBehavior is what the application does for one kind of page. Every place
// that has to treat kinds differently asks this table. A nil function means the
// kind does not have that ability.
type pageBehavior struct {
	ready   func(*page) bool // its main content can be used without another read
	settled func(*page) bool // opening it has finished
	details func(*page) bool // there is a detail panel to show or hide

	// target completes the description that finds this page again. A kind found
	// by revision and path has a locator instead.
	target  func(*page) *navPageTarget
	locator func(*page) (revision, path string)

	// revive checks a saved description and returns the one a page opened from
	// it would have; reopen reads that page.
	revive func(*navPageTarget) (*navPageTarget, string)
	reopen func(*App, context.Context, *gitread.Repo, *navPageTarget, recentHistoryPolicy) (func(*page), error)

	top     func(*page) listTop
	view    func(*App, *ui.Context, *session, *page)
	refresh func(*App, *session, *page)
	restore func(*App, *pageRestoreRead)
}

func (p *page) behavior() pageBehavior { return behaviorOf(p.Kind()) }

func behaviorOf(kind pagekind.Kind) pageBehavior {
	v := pageBehavior{settled: detailSettled, view: (*App).detailView, refresh: (*App).refreshDetailPage, restore: (*App).restoreDetailPage}
	switch kind {
	case pagekind.History:
		v = historyBehavior()
		v.target = queryTarget
	case pagekind.Revision:
		v = historyBehavior()
		v.target, v.revive, v.reopen = queryTarget, navigator.ReviveRevision, (*App).reopenRevision
	case pagekind.File:
		v = historyBehavior()
		v.locator = fileLocator
	case pagekind.Working:
		v.details, v.top, v.target = hasFileRoots, filesTop, navigator.WorkingTarget[*page]
	case pagekind.Stash:
		v.details, v.target = hasFileRoots, stashTarget
	case pagekind.Compare:
		v.details, v.top, v.target = comparisonHasDetails, filesTop, comparisonTarget
		v.revive, v.reopen = navigator.ReviveComparison, (*App).reopenComparison
	case pagekind.Artifact:
		v.settled, v.target = (*page).hasSource, artifactTarget
		v.view, v.refresh, v.restore = (*App).artifactPageView, (*App).refreshArtifactPage, (*App).restoreArtifactPage
	case pagekind.Search:
		v.ready, v.settled, v.details, v.top = searchReady, primaryCompleted, hasMatches, searchTop
		v.target, v.revive, v.reopen = searchTarget, navigator.ReviveSearch, (*App).reopenSearch
		v.view, v.refresh, v.restore = (*App).matchesView, (*App).refreshSearchPage, (*App).restoreSearchPage
	case pagekind.Blame:
		v.ready, v.settled, v.top, v.locator = blameShown, blameShown, blameTop, navigator.BlameLocator[*page]
		v.view, v.refresh = (*App).blameView, (*App).refreshBlamePage
	case pagekind.Tag:
		v.ready, v.settled, v.top = tagShown, hasTag, tagTop
		v.target, v.revive, v.reopen = tagTarget, navigator.ReviveTag, (*App).reopenTag
		v.view, v.refresh, v.restore = (*App).tagView, (*App).refreshTagPage, (*App).restoreTagPage
	case pagekind.Todo:
		v.settled, v.details, v.top = discussion.TodoSettled[*page], todoHasDetails, todoTop
		v.view, v.refresh, v.restore = (*App).todoPageView, (*App).refreshTodoPage, (*App).restoreTodoPage
	}
	return v
}

func historyBehavior() pageBehavior {
	return pageBehavior{ready: historyReady, settled: historySettled, details: commitHasDetails, top: historyTop,
		view: (*App).detailView, refresh: (*App).refreshHistoryPage, restore: (*App).restoreHistoryPage}
}

func historyReady(p *page) bool {
	return (history.Availability{Published: p.primaryReady, Rows: p.timeline.Len(), Indexed: p.historyIndex != nil}).Ready()
}
func historySettled(p *page) bool {
	return (history.Availability{Rows: p.timeline.Len(), Completed: p.primaryJob.Completed}).Settled()
}
func commitHasDetails(p *page) bool {
	return renderedDetailPage(p).CommitID() != ""
}
func hasFileRoots(p *page) bool { return p.files.Tree().RootCount() > 0 }
func detailSettled(p *page) bool {
	return pages.DetailSettled(p.hasSource(), p.hasDiff(), p.detailJob.Completed)
}
func comparisonHasDetails(p *page) bool {
	return p.compare.HasDetails(p.comparison)
}
func searchReady(p *page) bool {
	return p.search.PageReady()
}
func primaryCompleted(p *page) bool { return p.primaryJob.Completed }
func hasMatches(p *page) bool       { return p.search.Count() > 0 }
func blameShown(p *page) bool       { return p.blame.Shown() }
func tagShown(p *page) bool         { return p.tagContent.Shows(p.tag.DocumentTarget(p.SourceRevision())) }
func hasTag(p *page) bool           { return p.tagContent.Loaded() }

func todoHasDetails(p *page) bool {
	return p.notes.TodoHasDetails(p.info.Hidden())
}

func (a *App) artifactPageView(c *ui.Context, _ *session, p *page) { a.artifactView(c, p) }
func (a *App) todoPageView(c *ui.Context, s *session, p *page) {
	a.collaborationView(c, s, p, false)
}
