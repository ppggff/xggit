package detailread

import (
	"context"
	"time"
	"xggit/internal/gitread"
)

func comparisonStatistics(ctx context.Context, repo *gitread.Repo, comparison gitread.Comparison) (map[string]gitread.File, string) {
	// Optional metadata shares one bounded deadline across name-status/numstat,
	// including SSH, without extending source browsing by per-process timeouts.
	statsCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	files, err := repo.Changes(statsCtx, comparison)
	if err != nil {
		return nil, err.Error()
	}
	changes := make(map[string]gitread.File, len(files))
	for _, file := range files {
		changes[file.Path] = file
	}
	return changes, ""
}
