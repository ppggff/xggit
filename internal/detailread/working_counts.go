package detailread

import (
	"context"
	"time"
	"xggit/internal/gitread"
)

// WorkingCounts uses the same path queries as Files, without numstat or blob
// reads. In particular, staged edits can cancel in the HEAD-to-worktree diff.
// Keep the chosen result authoritative and omit unknown counts on timeout.
func WorkingCounts(ctx context.Context, repo *gitread.Repo, comparison gitread.Comparison, files []gitread.File) map[string]int {
	count := func(files []gitread.File) int {
		paths := make(map[string]struct{}, len(files))
		for _, f := range files {
			paths[f.Path] = struct{}{}
		}
		return len(paths)
	}
	counts := map[string]int{comparison.Scope: count(files)}
	budget := time.Second / 2
	if repo.Endpoint.Host != "" {
		budget = 2 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	var extra []gitread.File
	if comparison.Scope == "all" {
		for _, f := range files {
			if f.Status == "?" {
				extra = append(extra, f)
			}
		}
		counts["untracked"] = count(extra)
	} else if comparison.Scope == "untracked" {
		extra = files
	} else if list, err := repo.Untracked(ctx); err == nil {
		extra = list
		counts["untracked"] = count(list)
	}
	for _, scope := range []string{"all", "staged", "unstaged", "conflicts"} {
		if ctx.Err() != nil {
			break
		}
		if scope == comparison.Scope {
			continue
		}
		var list []gitread.File
		var err error
		if scope == "conflicts" {
			list, err = repo.Conflicts(ctx)
		} else {
			c := comparison
			c.Scope = scope
			list, err = repo.ChangedPaths(ctx, c)
			if scope == "all" {
				if _, ok := counts["untracked"]; !ok {
					continue
				}
				list = append(list, extra...)
			}
		}
		if err == nil {
			counts[scope] = count(list)
		}
	}
	return counts
}
