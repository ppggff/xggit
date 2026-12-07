package app

import (
	"context"
	"fmt"
	"path"
	"strings"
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

func validRecentHistoryPath(p string) bool {
	return !strings.ContainsRune(p, 0) && !path.IsAbs(p) && p != ".." && !strings.HasPrefix(path.Clean(p), "../")
}
func validRecentHistoryQuery(q *gitread.Query) bool {
	if q == nil || len(q.Tips) == 0 || q.Skip != 0 || q.Limit != 0 || q.Order != "date" && q.Order != "topo" {
		return false
	}
	switch q.Kind {
	case "提交", "提交信息", "作者", "提交者", "代码变更":
	default:
		return false
	}
	for _, ids := range [][]string{q.Tips, q.Exact} {
		for _, id := range ids {
			if !fixedFileRevision(id) {
				return false
			}
		}
	}
	if !validRecentHistoryPath(q.Path) || strings.ContainsRune(q.Text+q.Since+q.Until, 0) {
		return false
	}
	for _, f := range q.Filters {
		if !validRecentHistoryPath(f.Path) || strings.ContainsRune(f.Since+f.Until, 0) {
			return false
		}
	}
	return true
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
			can[co.OID] = len(folds.Foldable(co.OID)) > 0
		}
	}
	return func(p *page) {
		p.title = "提交 · " + gitread.Short(q.Tips[0])
		p.query = q
		p.queryText, p.queryKind, p.searchRegexp = q.Text, q.Kind, q.Regexp
		p.queryPath, p.since, p.until, p.follow = q.Path, q.Since, q.Until, q.Follow
		p.historyFilters = append([]gitread.HistoryFilter(nil), q.Filters...)
		p.commits, p.more, p.historyIndex, p.graph, p.canFold = commits, more, index, layout, can
	}, nil
}
