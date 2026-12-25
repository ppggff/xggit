package app

import (
	"context"
	"fmt"
	"xggit/internal/feature/search"
	"xggit/internal/pagekind"

	"path/filepath"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
	"xggit/internal/searchread"
)

// historyResultsDisabled is why a command for results has none in the history.
func historyResultsDisabled(p *page, id string) string {
	switch {
	case p.restoreUnfinished() || p.primaryJob.Busy:
		return "请等待读取完成"
	case !hasHistory(p) || len(p.graph.Rows) == 0:
		return "当前页面没有搜索结果"
	case id == "search.navigate" && p.query.Text == "" && len(p.query.Exact) == 0:
		return "请先执行历史搜索"
	}
	return ""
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
	r, rev := p.repo, p.sourceRev
	reader := a.fileReader()
	a.taskRepo(&p.fileJob, r, "open-search-result", func(ctx context.Context) (func(), error) {
		load := readingLoad{ReadingTarget: readtarget.ReadingTarget{Comparison: gitread.Comparison{New: rev}, SinglePath: hit.Path}}
		if err := load.prepare(ctx, reader, r, readingPolicy{sourceVersion: rev}); err != nil {
			return nil, err
		}
		content := load.content
		return func() {
			q := newReadingPage(r, "文件 · "+filepath.Base(hit.Path), load)
			var err error
			if content.Large {
				err = fmt.Errorf("搜索结果文件超过当前读取上限")
			} else {
				_, err = searchread.ContextLines(content.Raw, hit)
			}
			if err != nil {
				p.fileJob.Err = err.Error()
				p.fileJob.Result = "content-error"
				p.fileJob.Completed = false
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
	if p.kind == pagekind.Search {
		v := p.search.Navigation(resultProjection(p).value)
		v.ProjectionToken, v.SelectionToken = resultProjectionToken(p), resultSelectionToken(p)
		v.ContextState = loadState(p.searchJob, p.search.Ready(), false)
		return v
	}
	if hasHistory(p) && (p.query.Text != "" || len(p.query.Exact) > 0) {
		return &search.Navigation{Kind: "history", Count: len(p.graph.Rows), Index: p.row + 1, CanPrevious: p.row > 0, CanNext: len(p.graph.Rows) > 0 && (p.row+1 < len(p.graph.Rows) || p.more)}
	}
	return nil
}
