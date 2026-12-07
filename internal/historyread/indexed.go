// Package historyread owns repository read preparation for command executors.
// It contains no UI, application state, storage, or command-dispatch callbacks.
package historyread

import (
	"context"

	"xggit/internal/gitread"
)

func Indexed(ctx context.Context, r *gitread.Repo, q gitread.Query, all bool, index *gitread.HistoryIndex, autoLimit ...int) ([]gitread.Commit, bool, *gitread.HistoryIndex, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, nil, err
	}
	if (all || len(autoLimit) > 0 && autoLimit[0] == -1) && index == nil && q.Skip == 0 && q.BranchTraversal() && r.Endpoint.Host == "" {
		commits, snapshot, err := r.FullBranchHistory(ctx, q)
		return commits, false, snapshot, err
	}
	if !index.TotalKnown() || !index.Matches(r, q) {
		var err error
		index, err = index.Resolve(ctx, r, q)
		if err != nil {
			return nil, false, nil, err
		}
	}
	limit := q.Limit
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	if all || q.Skip == 0 && len(autoLimit) > 0 && (autoLimit[0] == -1 || autoLimit[0] > 0 && index.Len() <= autoLimit[0]) {
		limit = 0
	}
	commits, more, err := index.Read(ctx, q.Skip, limit)
	return commits, more, index, err
}
