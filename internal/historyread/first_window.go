package historyread

import (
	"context"
	"fmt"

	"xggit/internal/gitread"
)

// A PendingWindow continues precisely the indexed traversal that supplied the
// first screen. It owns no running job and makes no changes to the first view.
type PendingWindow struct {
	remote []gitread.Commit
	index  *gitread.HistoryIndex
	cached *WindowResult
	cache  *BranchWindows
	stamp  string
}

// CanStage preserves paging, restoration, folded graphs and remote read policy.
func (req WindowRequest) CanStage(repo *gitread.Repo) bool {
	return repo != nil && repo.Endpoint.Host == "" && (req.Query.BranchTraversal() || req.Query.MessageTraversal()) &&
		req.Query.Skip == 0 && req.Index == nil && req.RestoreCount == 0 &&
		len(req.Folds)+len(req.Anchors)+len(req.Prefix) == 0 &&
		(req.All || req.AutoLimit == -1 || req.AutoLimit >= LargeBranchCommits) && !req.singleBranchStream(repo)
}
func (b *BranchWindows) First(ctx context.Context, repo *gitread.Repo, req WindowRequest, cursor string) (WindowResult, *PendingWindow, error) {
	if req.CanStartRemote(repo) {
		return firstRemote(ctx, repo, req)
	}
	if !req.CanStage(repo) {
		w, err := ReadWindow(ctx, repo, req)
		return w, nil, err
	}
	var next PendingWindow
	if b != nil {
		next.stamp = repo.MessageHistoryStamp(ctx)
		if next.stamp != "" {
			next.cache = b
			if hit, ok := b.lookup(ctx, repo, next.stamp, req); ok {
				next.cached = &hit
				next.index = hit.Index
			}
		}
	}
	if next.index == nil && req.Query.MessageTraversal() {
		return next.firstMessage(ctx, repo, req, cursor)
	}
	if next.index == nil {
		index, err := repo.HistoryIndex(ctx, req.Query)
		if err != nil {
			return WindowResult{}, nil, err
		}
		next.index = index
	}
	if next.index.Len() < LargeBranchCommits || !req.All && req.AutoLimit >= 0 && next.index.Len() > req.AutoLimit {
		var data WindowResult
		var err error
		if next.cached != nil {
			data, err = next.Complete(ctx, repo, req)
		} else {
			req.Index = next.index
			req.WithinAutoLimit = false
			data, err = ReadWindow(ctx, repo, req)
		}
		if err == nil && data.More && req.Compact && req.Query.BranchTraversal() && req.ShareCommits && next.stamp != "" {
			b.compactPrevious(ctx, repo, next.stamp, req.Previous.Commits)
			// A cached first page also owns its entire traversal. Admit it
			// only after compaction, under the existing per-session budget.
			if next.cached == nil && data.Index.HasPackedIDs() {
				b.remember(ctx, repo, next.stamp, data, true)
			}
			err = ctx.Err()
		}
		return data, nil, err
	}
	count := req.Query.Limit
	if count <= 0 || count > 1000 {
		count = 200
	}
	start := 0
	if cursor != "" {
		if pos := next.index.Position(cursor); pos >= count {
			start = min(pos-count/2, next.index.Len()-count)
		}
	}
	var commits []gitread.Commit
	if next.cached != nil {
		commits = cloneBranchWindow(WindowResult{Commits: next.cached.Commits[start : start+count]}).Commits
	} else if req.Compact || req.compactBySize(repo) {
		var err error
		if next.stamp == "" || len(req.Previous.Commits) == 0 {
			commits, err = next.index.ReadPreviewSummaries(ctx, start, count)
		} else {
			commits, err = next.index.ReadIndexedSummaries(ctx, start, count, req.Previous.Commits, &req.Previous.Positions)
		}
		if err != nil {
			return WindowResult{}, nil, err
		}
	} else {
		var err error
		commits, _, err = next.index.Read(ctx, start, count)
		if err != nil {
			return WindowResult{}, nil, err
		}
	}
	first, err := req.layoutWindow(ctx, WindowResult{Index: next.index, Commits: commits, Start: start, More: start+count < next.index.Len()}, nil)
	if err != nil {
		return WindowResult{}, nil, err
	}
	return first, &next, nil
}
func (n *PendingWindow) Complete(ctx context.Context, repo *gitread.Repo, req WindowRequest) (WindowResult, error) {
	if err := ctx.Err(); err != nil {
		return WindowResult{}, err
	}
	if n == nil || repo == nil || !n.index.Matches(repo, req.Query) || n.index.Binding() != gitread.BindingFromContext(repo.Context(ctx)) {
		return WindowResult{}, fmt.Errorf("历史补全与原读取不匹配")
	}
	if n.remote != nil {
		var data WindowResult
		for n != nil {
			var err error
			data, n, err = n.Advance(ctx, repo, req)
			if err != nil {
				return WindowResult{}, err
			}
		}
		return data, nil
	}
	if n.cached != nil {
		w := copyBranchWindow(*n.cached, req.ShareCommits)
		if w.Graph.Lanes == 0 {
			w.Graph = req.buildGraph(w.Commits, nil)
		}
		return w, ctx.Err()
	}
	if !n.index.TotalKnown() {
		return n.fullMessage(ctx, repo, req)
	}
	req.Index = n.index
	req.All = true
	if n.stamp == "" {
		// No trustworthy local source (e.g. shallow history or grafts).
		req.Previous = PreviousWindow{}
	}
	w, err := ReadWindow(ctx, repo, req)
	if err == nil && n.cache != nil {
		n.cache.remember(ctx, repo, n.stamp, w, req.ShareCommits)
	}
	return w, err
}
