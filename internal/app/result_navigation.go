package app

// Cross-feature coordination. Connect result selection and matched-file opening to page
// navigation.

import (
	"context"
	"fmt"

	"xggit/internal/feature/pages"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// Open a page only after validating the exact payload which will be
// displayed. In WORKTREE this catches stale grep line numbers without a second
// read between validation and page publication.
func (a *App) openMatchedFile(v *readLifecycleIntent, hit gitread.Match) error {
	e := a.commands.active
	if v == nil || v.owner == nil || v.origin == nil || v.route != "search.open" || e == nil || lifecycleOf(e) != v || !e.Kernel.Running() {
		return fmt.Errorf("missing formal search result execution")
	}
	p := v.origin
	r, rev := p.repo, p.SourceRevision()
	reader := a.fileReader()
	a.taskRepo(p.fileReadSlot(), r, "open-search-result", func(ctx context.Context) (func(), error) {
		opening := search.FileFor(rev, hit)
		load := pages.Load{ReadingTarget: opening.Target}
		if err := load.Prepare(ctx, readingSources(reader), r, pages.LoadPolicy{SourceVersion: rev}); err != nil {
			return nil, err
		}
		content := load.Content
		return func() {
			q := newReadingPage(r, opening.Title(), load)
			if err := opening.Check(content); err != nil {
				p.settleFileRead("content-error", false, err.Error())
				a.commandContentFailure(err)
				return
			}
			a.cancelKeyboardTransfer()
			a.openPreparedReading(v, q, content, "source", opening.Hit.Line)
		}, nil
	})
	return nil
}

func resultNavigationState(p *page) *search.Navigation {
	if p.Kind() == pagekind.Search {
		v := resultProjection(p)
		return p.search.NavigationState(v.Summary(), v.ProjectionToken(p.commandInstance), v.SelectionToken(p.commandInstance), p.searchJob.LoadStatus().State(p.search.Ready(), false))
	}
	if !hasHistory(p) {
		return nil
	}
	return search.HistoryNavigation(p.timeline.Criteria().Text, p.timeline.ExactCount(), p.timeline.Visible(), p.timeline.Row(), p.timeline.More())
}
