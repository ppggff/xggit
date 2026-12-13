package historyread

import (
	"context"
	"fmt"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// PreviousWindow is one frozen commit generation. Positions may be
// empty for a folded view. OIDs and provenance are checked on reuse.
type PreviousWindow struct {
	Commits   []gitread.Commit
	Positions graph.CommitIndex
}

// WindowRequest describes one immutable traversal. Publication, user drafts,
// reading positions, inverse payloads and follow-up reads stay in the Core.
type WindowRequest struct {
	Query                   gitread.Query
	All, WithinAutoLimit    bool
	Index                   *gitread.HistoryIndex
	AutoLimit, RestoreCount int
	Anchors                 []string
	Prefix                  []gitread.Commit
	Previous                PreviousWindow
	Compact                 bool
	// ShareCommits opts into immutable results, including parent slices and graph rows.
	// The caller must also keep Previous and its parent lists immutable.
	ShareCommits bool
	Folds        map[string]bool
}

type WindowResult struct {
	Commits  []gitread.Commit
	More     bool
	Index    *gitread.HistoryIndex
	Graph    graph.Layout
	Foldable map[string]bool
	Start    int
}

func ReadWindow(ctx context.Context, repo *gitread.Repo, request WindowRequest) (WindowResult, error) {
	var result WindowResult
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if repo == nil {
		return result, fmt.Errorf("历史读取缺少仓库")
	}
	commits, more, index, err := request.list(ctx, repo)
	if err == nil && request.WithinAutoLimit && !request.All && request.AutoLimit >= 0 && index.Len() > request.AutoLimit {
		limit := request.Query.Limit
		if limit <= 0 || limit > 1000 {
			limit = 200
		}
		commits = commits[:min(limit, len(commits))]
		more = len(commits) < index.Len()
	}
	if err == nil && request.RestoreCount > len(commits) && index != nil {
		if request.Compact && (repo.Endpoint.Host != "" || request.Query.BranchTraversal()) {
			start := min(index.Len(), max(0, request.Query.Skip))
			count := min(index.Len()-start, request.RestoreCount)
			commits, err = index.ReadSummaries(ctx, start, count, commits)
			more = start+count < index.Len()
		} else {
			commits, more, err = index.Read(ctx, request.Query.Skip, request.RestoreCount)
		}
	}
	if err != nil {
		return result, err
	}
	if len(request.Anchors) > 0 && index != nil {
		start, end := request.Query.Skip, request.Query.Skip+len(commits)
		for _, id := range request.Anchors {
			if pos := index.Position(id); pos >= 0 {
				if pos < start {
					start = pos
				}
				if pos >= end {
					end = pos + 1
				}
			}
		}
		if start != request.Query.Skip || end != request.Query.Skip+len(commits) {
			if request.Compact && (repo.Endpoint.Host != "" || request.Query.BranchTraversal()) {
				commits, err = index.ReadSummaries(ctx, start, end-start, commits)
				more = end < index.Len()
			} else {
				commits, more, err = index.Read(ctx, start, end-start)
			}
			if err != nil {
				return result, err
			}
		}
		result.Start = start
	} else {
		result.Start = request.Query.Skip
	}
	result.Commits = commits
	if len(request.Prefix) > 0 {
		result.Commits = make([]gitread.Commit, len(request.Prefix)+len(commits))
		copy(result.Commits, request.Prefix)
		copy(result.Commits[len(request.Prefix):], commits)
	}
	result.More, result.Index = more, index
	return request.layoutWindow(ctx, result, request.Folds)
}

func (req WindowRequest) buildGraph(commits []gitread.Commit, folds map[string]bool) graph.Layout {
	if req.ShareCommits {
		return graph.BuildIndexed(commits, folds)
	}
	return graph.BuildPublished(commits, folds)
}

func (req WindowRequest) layoutWindow(ctx context.Context, result WindowResult, folded map[string]bool) (WindowResult, error) {
	result.Graph = req.buildGraph(result.Commits, folded)
	choices, err := foldEligibility(ctx, result.Graph, result.Commits)
	if err != nil {
		return WindowResult{}, err
	}
	result.Foldable = choices
	return result, nil
}

// Only two-parent merges can expose a fold control. Most file and partial
// windows need no extra ancestry tables.
func foldEligibility(ctx context.Context, layout graph.Layout, commits []gitread.Commit) (map[string]bool, error) {
	choices := map[string]bool{}
	var folds *graph.FoldIndex
	for i := range commits {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		co := &commits[i]
		if len(co.Parents) != 2 {
			continue
		}
		if folds == nil {
			folds = layout.FoldIndex(commits)
		}
		choices[co.OID] = folds.CanFold(co.OID)
	}
	return choices, ctx.Err()
}
