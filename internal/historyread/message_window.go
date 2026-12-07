package historyread

import (
	"context"
	"fmt"
	"slices"
	"xggit/internal/gitread"
)

func windowStamp(ctx context.Context, repo *gitread.Repo, q gitread.Query) string {
	if q.MessageTraversal() {
		return repo.MessageHistoryStamp(ctx)
	}
	return repo.BranchHistoryStamp(ctx)
}
func (n *PendingWindow) firstMessage(ctx context.Context, repo *gitread.Repo, req WindowRequest, cursor string) (WindowResult, *PendingWindow, error) {
	if n.stamp == "" {
		w, err := ReadWindow(ctx, repo, req)
		return w, nil, err
	}
	commits, index, err := repo.MessageHistory(ctx, req.Query, n.stamp, 0)
	if err != nil {
		return WindowResult{}, nil, err
	}
	n.index = index
	if !index.TotalKnown() && cursor != "" && !slices.ContainsFunc(commits, func(c gitread.Commit) bool { return c.OID == cursor }) {
		match, err := repo.MessageMatchesCommit(ctx, req.Query, cursor)
		if err != nil && ctx.Err() != nil {
			return WindowResult{}, nil, ctx.Err()
		}
		if match || err != nil {
			w, err := n.fullMessage(ctx, repo, req)
			return w, nil, err
		}
	}
	w, err := layoutWindow(ctx, WindowResult{Commits: commits, Index: index, More: !index.TotalKnown()}, nil)
	if err != nil {
		return WindowResult{}, nil, err
	}
	if index.TotalKnown() {
		if n.cache != nil {
			n.cache.remember(ctx, repo, n.stamp, req.Query, w)
		}
		return w, nil, nil
	}
	return w, n, nil
}
func (n *PendingWindow) fullMessage(ctx context.Context, repo *gitread.Repo, req WindowRequest) (WindowResult, error) {
	limit := req.AutoLimit
	if req.All {
		limit = -1
	}
	commits, index, err := repo.MessageHistory(ctx, req.Query, "", limit)
	if err != nil {
		return WindowResult{}, err
	}
	if !index.ExtendsPrefix(n.index) || repo.MessageHistoryStamp(ctx) != n.stamp {
		return WindowResult{}, fmt.Errorf("提交搜索来源已变化，请重新搜索")
	}
	w, err := layoutWindow(ctx, WindowResult{Commits: commits, Index: index, More: len(commits) < index.Len()}, nil)
	if err == nil && n.cache != nil {
		n.cache.remember(ctx, repo, n.stamp, req.Query, w)
	}
	return w, err
}
