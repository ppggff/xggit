package history

import (
	"context"
	"fmt"

	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyread"
)

type Located struct {
	Metadata   *historyread.Repository
	KeepWindow bool
	Commit     gitread.Commit
	Index      *gitread.HistoryIndex
	Query      gitread.Query
	Commits    []gitread.Commit
	Layout     graph.Layout
	CanFold    map[string]bool
	Position   int
}

func prepareHistoryLocation(ctx context.Context, r *gitread.Repo, target string, q gitread.Query, snapshot *gitread.HistoryIndex, folds map[string]bool) (Located, error) {
	c, e := r.Commit(ctx, target)
	if e != nil {
		return Located{}, fmt.Errorf("无法定位版本 %q，请检查提交 ID、分支或标签是否存在。\n%s", target, e)
	}
	if !snapshot.TotalKnown() || !snapshot.Matches(r, q) {
		snapshot, e = snapshot.Resolve(ctx, r, q)
		if e != nil {
			return Located{}, e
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
			return Located{}, e
		}
		layout = graph.Build(cs, folds)
		foldIndex := graph.NewFoldIndex(cs)
		for _, co := range cs {
			if len(co.Parents) == 2 {
				can[co.OID] = foldIndex.CanFold(co.OID)
			}
		}
	}

	return Located{Commit: c, Index: snapshot, Query: q, Commits: cs, Layout: layout, CanFold: can, Position: pos}, nil
}

// Location contains only frozen read inputs. Publication still checks
// the live source, destination and the original task on the UI thread.
type Location struct {
	Scope                             Range
	Index                             *gitread.HistoryIndex
	Folds                             map[string]bool
	Target                            string
	All, Latest, Refresh, FromHistory bool
	AutoLimit                         int
}

func (v Location) Read(ctx context.Context, r *gitread.Repo) (Located, bool, error) {
	scope, snapshot, folds, target := v.Scope, v.Index, v.Folds, v.Target
	all, auto, latest, refreshScope, wasHistory := v.All, v.AutoLimit, v.Latest, v.Refresh, v.FromHistory
	q := scope.query
	var metadata *historyread.Repository
	if refreshScope {
		fresh, err := gitread.Open(ctx, r.Location())
		if err != nil {
			return Located{}, false, err
		}
		if fresh.Identity() != r.Identity() {
			return Located{}, false, fmt.Errorf("仓库来源已变化")
		}
		q, metadata, err = scope.Refreshed(ctx, fresh)
		if err != nil {
			return Located{}, false, err
		}
		r = fresh
		snapshot = nil
	}
	if latest {
		cs, _, index, err := historyread.Indexed(ctx, r, q, false, nil)
		if err != nil {
			return Located{}, false, err
		}
		if len(cs) == 0 {
			return Located{}, false, fmt.Errorf("no_matches")
		}
		layout := graph.Build(cs, folds)
		can := map[string]bool{}
		idx := graph.NewFoldIndex(cs)
		for _, c := range cs {
			if len(c.Parents) == 2 {
				can[c.OID] = idx.CanFold(c.OID)
			}
		}
		prepared := Located{Metadata: metadata, Commit: cs[0], Index: index, Query: q, Commits: cs, Layout: layout, CanFold: can}
		return prepared, false, nil
	}
	prepared, err := prepareHistoryLocation(ctx, r, target, q, snapshot, folds)
	if err != nil {
		return Located{}, false, err
	}
	outside := prepared.Position < 0 || !wasHistory
	if outside {
		q := gitread.Query{Tips: []string{prepared.Commit.OID}, Limit: q.Limit}
		cs, _, index, err := historyread.Indexed(ctx, r, q, all, nil, auto)
		if err != nil {
			return Located{}, false, err
		}
		prepared.Query, prepared.Commits, prepared.Index = q, cs, index
		prepared.Layout = graph.Build(cs, nil)
		prepared.CanFold = map[string]bool{}
		idx := graph.NewFoldIndex(cs)
		for _, c := range cs {
			if len(c.Parents) == 2 {
				prepared.CanFold[c.OID] = idx.CanFold(c.OID)
			}
		}
	} else {
		prepared.Metadata = metadata
	}
	return prepared, outside, nil
}
