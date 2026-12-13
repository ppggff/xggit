package historyread

import (
	"context"

	"xggit/internal/gitread"
)

// LoadedFilter retains one complete, immutable, unfiltered window for its
// owner page. The index and commit data can share the installed window.
type LoadedFilter struct {
	repo    *gitread.Repo
	stamp   string
	index   *gitread.HistoryIndex
	commits []gitread.Commit
}

func RememberLoadedFilter(ctx context.Context, repo *gitread.Repo, stamp string, req WindowRequest, w WindowResult) *LoadedFilter {
	if stamp == "" || !req.Query.BranchTraversal() || req.Query.Follow || w.Start != 0 || !w.Index.TotalKnown() {
		return nil
	}
	// A small initial batch may contain bodies even when subsequent pages
	// are summaries. Never search that mixed window as complete text. For
	// partial windows we only retain a stamp, so inspect just the last row.
	rows := w.Commits
	if w.More && len(rows) > 0 {
		rows = rows[len(rows)-1:]
	}
	for i := range rows {
		if rows[i].SummaryOnly {
			return nil
		}
	}
	if repo.LoadedHistoryStamp(ctx) != stamp {
		return nil
	}
	base := &LoadedFilter{repo: repo, stamp: stamp, index: w.Index}
	if !w.More && len(w.Commits) == w.Index.Len() && windowSize(WindowResult{Commits: w.Commits, Index: w.Index}) <= cachedLayoutBytes {
		base.commits = w.Commits
	}
	return base
}

// Pagination may add records to the original fixed index. The caller must
// still validate the stamp after the read before retaining the full payload.
func (b *LoadedFilter) PaginationStamp(repo *gitread.Repo, index *gitread.HistoryIndex) string {
	if b == nil || b.repo != repo || b.index != index || b.commits != nil {
		return ""
	}
	return b.stamp
}

func (b *LoadedFilter) Read(ctx context.Context, repo *gitread.Repo, req WindowRequest) (WindowResult, bool) {
	if b == nil || repo != b.repo || len(b.commits) != b.index.Len() || req.RestoreCount != 0 || len(req.Anchors)+len(req.Prefix) != 0 || !CanFilterLoaded(req.Query) || repo.LoadedHistoryStamp(ctx) != b.stamp {
		return WindowResult{}, false
	}
	limit := req.AutoLimit
	if req.All {
		limit = -1
	}
	commits, index, err := repo.FilterLoadedHistory(ctx, req.Query, b.index, b.commits, limit)
	if err != nil || index == nil || req.Query.Kind == "提交" && req.Query.Text != "" && repo.LoadedHistoryStamp(ctx) != b.stamp {
		return WindowResult{}, false
	}
	w, err := req.layoutWindow(ctx, WindowResult{Commits: commits, Index: index, More: len(commits) < index.Len()}, req.Folds)
	return w, err == nil
}

func CanFilterLoaded(q gitread.Query) bool {
	if q.Skip != 0 || q.Follow || q.Path != "" || q.Since != "" || q.Until != "" || len(q.Filters)+len(q.Exact) != 0 {
		return false
	}
	return q.Text == "" || !q.Regexp && (q.Kind == "提交" || q.Kind == "提交信息")
}
