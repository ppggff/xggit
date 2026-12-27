package app

// Cross-feature coordination. Recover the history reading policy and window for a recently
// visited page.

import (
	"context"
	"fmt"
	"xggit/internal/historyread"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// Capture settings on the UI thread. A background read never consults live prefs.
type recentHistoryPolicy struct {
	batch, autoLimit int
	all              bool
}

func (a *App) recentHistoryPolicy() recentHistoryPolicy {
	return recentHistoryPolicy{batch: a.historyBatchSize(), autoLimit: a.prefs.AutoHistoryLimit, all: a.prefs.HistoryBatch == 0}
}

func readRecentHistoryPage(ctx context.Context, r *gitread.Repo, query gitread.Query, policy recentHistoryPolicy) (func(*page), error) {
	q := cloneUIQuery(query)
	q.Limit = policy.batch
	// Validate every frozen root/selection even if the saved predicate matches
	// nothing. One bounded Git traversal avoids a remote round trip per OID.
	ids := append([]string(nil), q.Tips...)
	seen := map[string]bool{}
	for _, id := range ids {
		seen[id] = true
	}
	for _, id := range q.Exact {
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	roots, err := r.History(ctx, gitread.Query{Tips: ids, Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(roots) == 0 {
		return nil, fmt.Errorf("提交不存在")
	}
	commits, more, index, err := historyread.Indexed(ctx, r, q, policy.all, nil, policy.autoLimit)
	if err != nil {
		return nil, err
	}
	layout := graph.Build(commits, nil)
	folds := graph.NewFoldIndex(commits)
	can := map[string]bool{}
	for _, co := range commits {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(co.Parents) == 2 {
			can[co.OID] = folds.CanFold(co.OID)
		}
	}
	return func(p *page) {
		p.installPageState(p.withTitle("提交 · " + gitread.Short(q.Tips[0])))
		p.installTimeline(p.timeline.WithQuery(q))
		p.installTimeline(p.timeline.WithDraft(p.timeline.Draft().Show(q)).WithFollow(q.Follow))
		p.installTimeline(p.timeline.Accept(commits, layout).WithMore(more).WithCanFold(can))
		p.installHistoryIndex(index)
	}, nil
}
