package app

// Cross-feature coordination. Connect result selection and matched-file opening to page
// navigation.

import (
	"context"
	"fmt"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/search"
	"xggit/internal/pagekind"

	"path/filepath"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
	"xggit/internal/searchread"
)

// historyResultsDisabled is why a command for results has none in the history.
func historyResultsDisabled(p *page, id string) string {
	return historyConditionsFor(p).Disabled(id, "")
}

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
		load := pages.Load{ReadingTarget: readtarget.ForFile(gitread.Comparison{New: rev}, "", hit.Path, 0)}
		if err := load.Prepare(ctx, readingSources(reader), r, pages.LoadPolicy{SourceVersion: rev}); err != nil {
			return nil, err
		}
		content := load.Content
		return func() {
			q := newReadingPage(r, "文件 · "+filepath.Base(hit.Path), load)
			var err error
			if content.Large {
				err = fmt.Errorf("搜索结果文件超过当前读取上限")
			} else {
				_, err = searchread.ContextLines(content.Raw, hit)
			}
			if err != nil {
				p.settleFileRead("content-error", false, err.Error())
				a.commandContentFailure(err)
				return
			}
			a.cancelKeyboardTransfer()
			a.openPreparedReading(v, q, content, "source", hit.Line)
		}, nil
	})
	return nil
}

func resultNavigationState(p *page) *search.Navigation {
	if p.Kind() == pagekind.Search {
		v := p.search.Navigation(resultProjection(p).value)
		v.ProjectionToken, v.SelectionToken = resultProjectionToken(p), resultSelectionToken(p)
		v.ContextState = cli.LoadState(p.searchJob.LoadStatus(), p.search.Ready(), false)
		return v
	}
	if hasHistory(p) && (p.timeline.Criteria().Text != "" || p.timeline.ExactCount() > 0) {
		return &search.Navigation{Kind: "history", Count: p.timeline.Visible(), Index: p.timeline.Row() + 1, CanPrevious: p.timeline.Row() > 0, CanNext: p.timeline.Visible() > 0 && (p.timeline.Row()+1 < p.timeline.Visible() || p.timeline.More())}
	}
	return nil
}
