package historyread

import (
	"context"
	"fmt"
	"slices"

	"xggit/internal/gitread"
)

// Fresh SSH opens may start rendering before the ID walk finishes. Restores
// and refreshes with an anchor resolve the index first to keep the selection.
func (req WindowRequest) CanStartRemote(repo *gitread.Repo) bool {
	return repo != nil && repo.Endpoint.Host != "" && req.Query.BranchTraversal() &&
		req.Index == nil && req.Query.Skip == 0 && req.RestoreCount == 0 &&
		!slices.ContainsFunc(req.Anchors, func(id string) bool { return id != "" }) &&
		len(req.Folds)+len(req.Prefix)+len(req.Previous.Commits) == 0
}

func firstRemote(ctx context.Context, repo *gitread.Repo, req WindowRequest) (WindowResult, *PendingWindow, error) {
	q := req.Query
	if q.Limit <= 0 || q.Limit > 1000 {
		q.Limit = 200
	}
	rows, index, err := repo.FirstSummaries(ctx, q)
	if err != nil {
		return WindowResult{}, nil, err
	}
	w, err := req.layoutWindow(ctx, WindowResult{Commits: rows, Index: index, More: !index.TotalKnown()}, req.Folds)
	if err != nil || index.TotalKnown() {
		return w, nil, err
	}
	return w, &PendingWindow{index: index, remote: rows}, nil
}

// Grow the published prefix geometrically so graph reconstruction remains
// bounded even when bandwidth requires many smaller transport batches.
func (n *PendingWindow) Advance(ctx context.Context, repo *gitread.Repo, req WindowRequest) (WindowResult, *PendingWindow, error) {
	if n == nil || repo == nil || n.remote == nil {
		result, err := n.Complete(ctx, repo, req)
		return result, nil, err
	}
	if !n.index.Matches(repo, req.Query) || n.index.Binding() != gitread.BindingFromContext(repo.Context(ctx)) {
		return WindowResult{}, nil, fmt.Errorf("历史补全与原读取不匹配")
	}
	index, err := n.index.Resolve(ctx, repo, req.Query)
	if err != nil {
		return WindowResult{}, nil, err
	}
	end := len(n.remote)
	if req.All || req.AutoLimit == -1 || index.Len() <= req.AutoLimit {
		end = min(index.Len(), max(2000, end*2))
	}
	rest, index, err := index.NextSummaries(ctx, len(n.remote), end-len(n.remote))
	if err != nil {
		return WindowResult{}, nil, err
	}
	rows := append(slices.Clip(n.remote), rest...)
	data, err := req.layoutWindow(ctx, WindowResult{Commits: rows, Index: index, More: end < index.Len()}, req.Folds)
	if err != nil || !data.More || len(rest) == 0 {
		return data, nil, err
	}
	return data, &PendingWindow{index: index, remote: rows}, nil
}

func (req WindowRequest) list(ctx context.Context, repo *gitread.Repo) ([]gitread.Commit, bool, *gitread.HistoryIndex, error) {
	q := req.Query
	if !req.Compact || repo.Endpoint.Host == "" && !q.BranchTraversal() {
		return Indexed(ctx, repo, q, req.All || req.WithinAutoLimit, req.Index, req.AutoLimit)
	}
	index, err := req.Index.Resolve(ctx, repo, q)
	if err != nil {
		return nil, false, nil, err
	}
	start := min(index.Len(), max(0, q.Skip))
	count := index.Len() - start
	if !req.All && !(start == 0 && (req.AutoLimit == -1 || index.Len() <= req.AutoLimit)) {
		limit := q.Limit
		if limit <= 0 || limit > 1000 {
			limit = 200
		}
		count = min(count, limit)
	}
	count = min(index.Len()-start, max(count, req.RestoreCount))
	if req.ShareCommits && repo.Endpoint.Host == "" && start == 0 && count == index.Len() && len(req.Previous.Commits) > 0 {
		rows, sharedIndex, err := index.PublishedSummaries(ctx, req.Previous.Commits, &req.Previous.Positions)
		return rows, false, sharedIndex, err
	}
	rows, err := index.ReadIndexedSummaries(ctx, start, count, req.Previous.Commits, &req.Previous.Positions)
	return rows, start+count < index.Len(), index, err
}
