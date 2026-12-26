package historyread

import (
	"context"
	"fmt"

	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// LargeBranchCommits is the local threshold for progressive history.
const LargeBranchCommits = 2000

// PreviousWindow is one frozen commit generation. Positions may be
// empty for a folded view. OIDs and provenance are checked on reuse.
type PreviousWindow struct {
	commits   []gitread.Commit
	positions graph.CommitIndex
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
	// CompactLarge lets an initial local branch read choose summaries from
	// its actual traversal size when the caller has no previous size estimate.
	CompactLarge bool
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

func (req WindowRequest) compactBySize(repo *gitread.Repo) bool {
	return req.CompactLarge && !req.Compact && repo != nil && repo.Endpoint.Host == "" &&
		req.Query.BranchTraversal() && !req.Query.Follow && req.Query.Skip == 0 && len(req.Prefix) == 0 &&
		(req.All || req.AutoLimit == -1 || req.AutoLimit >= LargeBranchCommits || req.RestoreCount >= LargeBranchCommits)
}

func (req WindowRequest) singleBranchStream(repo *gitread.Repo) bool {
	return req.Index == nil && (req.All || req.AutoLimit == -1) && req.compactBySize(repo)
}

func ReadWindow(ctx context.Context, repo *gitread.Repo, request WindowRequest) (WindowResult, error) {
	var result WindowResult
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if repo == nil {
		return result, fmt.Errorf("历史读取缺少仓库")
	}
	if request.singleBranchStream(repo) {
		// A complete result already covers all anchors and restored counts.
		commits, index, err := repo.BranchHistoryForDisplay(ctx, request.Query, LargeBranchCommits)
		if err != nil {
			return result, err
		}
		return request.layoutWindow(ctx, WindowResult{Commits: commits, Index: index}, request.Folds)
	}
	if request.compactBySize(repo) {
		// Use the same fixed traversal that the auto limit needs for paging.
		index, err := request.Index.Resolve(ctx, repo, request.Query)
		if err != nil {
			return result, err
		}
		request.Index = index
		request.Compact = index.Len() >= LargeBranchCommits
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
	if more && request.ShareCommits && request.Compact && request.Query.Skip == 0 && len(request.Prefix) == 0 &&
		len(commits) <= 1000 && index != nil && index.Len() >= LargeBranchCommits {
		index = index.CompactForPaging(ctx)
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

// ReadFindWindow extends the fixed traversal just enough to expose the target.
// Keep selected commits and only open the folds that cover the requested row.
func ReadFindWindow(ctx context.Context, idx *gitread.HistoryIndex, start, end int, id string, folds map[string]bool, previous []gitread.Commit) (WindowResult, error) {
	rows, err := idx.ReadSummaries(ctx, start, end-start, previous)
	if err != nil {
		return WindowResult{}, err
	}
	pos := idx.Position(id) - start
	if pos < 0 || pos >= len(rows) || rows[pos].OID != id {
		return WindowResult{}, fmt.Errorf("定位窗口与原提交不一致")
	}
	if rows[pos].SummaryOnly {
		detail, _, err := idx.Read(ctx, start+pos, 1)
		if err != nil {
			return WindowResult{}, err
		}
		if len(detail) != 1 || detail[0].OID != id {
			return WindowResult{}, fmt.Errorf("定位目标信息已变化")
		}
		rows[pos] = detail[0]
	}
	if len(folds) > 0 {
		index := graph.NewFoldIndex(rows)
		for merge := range folds {
			if index.Foldable(merge)[id] {
				delete(folds, merge)
			}
		}
	}
	return (WindowRequest{ShareCommits: true}).layoutWindow(ctx, WindowResult{Commits: rows, Index: idx, Start: start, More: end < idx.Len()}, folds)
}

// Previous retains published summaries only for incremental reuse by the reader.
func Previous(cs []gitread.Commit, layout graph.Layout) PreviousWindow {
	return PreviousWindow{commits: cs, positions: layout.PublishedCommitIndex(cs)}
}
