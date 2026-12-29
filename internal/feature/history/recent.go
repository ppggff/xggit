package history

import (
	"context"
	"fmt"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyread"
	"xggit/internal/preferences"
)

// RecentWindow contains only the result of reopening a validated frozen
// query. A live page is not required until the result is ready to install.
type RecentWindow struct {
	query   gitread.Query
	commits []gitread.Commit
	layout  graph.Layout
	canFold map[string]bool
	more    bool
	Index   *gitread.HistoryIndex
}

func ReadRecentWindow(ctx context.Context, r *gitread.Repo, query gitread.Query, policy preferences.HistoryPolicy) (RecentWindow, error) {
	q := query.Clone()
	q.Limit = policy.Batch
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
		return RecentWindow{}, err
	}
	if len(roots) == 0 {
		return RecentWindow{}, fmt.Errorf("提交不存在")
	}
	commits, more, index, err := historyread.Indexed(ctx, r, q, policy.All, nil, policy.AutoLimit)
	if err != nil {
		return RecentWindow{}, err
	}
	layout := graph.Build(commits, nil)
	folds := graph.NewFoldIndex(commits)
	can := map[string]bool{}
	for _, co := range commits {
		if err := ctx.Err(); err != nil {
			return RecentWindow{}, err
		}
		if len(co.Parents) == 2 {
			can[co.OID] = folds.CanFold(co.OID)
		}
	}

	return RecentWindow{query: q, commits: commits, layout: layout, canFold: can, more: more, Index: index}, nil
}

func (w RecentWindow) Title() string { return "提交 · " + gitread.Short(w.query.Tips[0]) }
func (s State) WithRecentWindow(w RecentWindow) State {
	s = s.WithQuery(w.query)
	s = s.WithDraft(s.Draft().Show(w.query)).WithFollow(w.query.Follow)
	return s.Accept(w.commits, w.layout).WithMore(w.more).WithCanFold(w.canFold)
}

// StartRecent prepares selection on a private candidate before publication.
func (s State) StartRecent(requested Filter) State {
	applied := InstalledFilter(s.Query(), requested)
	s = s.WithAppliedFilter(&applied)
	if s.Len() > 0 {
		s = s.WithRow(0).Adding(s.ID(0))
	}
	return s
}
