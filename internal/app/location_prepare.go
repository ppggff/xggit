package app

import (
	"context"
	"fmt"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyread"
)

type locatedHistory struct {
	metadata   *historyread.Repository
	keepWindow bool
	commit     gitread.Commit
	index      *gitread.HistoryIndex
	query      gitread.Query
	commits    []gitread.Commit
	layout     graph.Layout
	canFold    map[string]bool
	position   int
}

func prepareHistoryLocation(ctx context.Context, r *gitread.Repo, target string, q gitread.Query, snapshot *gitread.HistoryIndex, folds map[string]bool) (locatedHistory, error) {
	c, e := r.Commit(ctx, target)
	if e != nil {
		return locatedHistory{}, fmt.Errorf("无法定位版本 %q，请检查提交 ID、分支或标签是否存在。\n%s", target, e)
	}
	if !snapshot.TotalKnown() || !snapshot.Matches(r, q) {
		snapshot, e = snapshot.Resolve(ctx, r, q)
		if e != nil {
			return locatedHistory{}, e
		}
	}
	pos := snapshot.Position(c.OID)
	var cs []gitread.Commit
	var layout graph.Layout
	can := map[string]bool{}
	if pos >= 0 {
		q.Skip = max(0, pos-30)
		cs, _, e = snapshot.Read(ctx, q.Skip, q.Limit)
		if e != nil {
			return locatedHistory{}, e
		}
		layout = graph.Build(cs, folds)
		foldIndex := graph.NewFoldIndex(cs)
		for _, co := range cs {
			if len(co.Parents) == 2 {
				can[co.OID] = foldIndex.CanFold(co.OID)
			}
		}
	}

	return locatedHistory{commit: c, index: snapshot, query: q, commits: cs, layout: layout, canFold: can, position: pos}, nil
}
