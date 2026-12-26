package compare

import (
	"context"

	"xggit/internal/gitread"
)

// ReadEnds completes the two commits of a comparison. One that cannot be read
// stays as it was.
func ReadEnds(ctx context.Context, repo *gitread.Repo, comparison gitread.Comparison, pair [2]gitread.Commit) [2]gitread.Commit {
	ids := [2]string{comparison.Old, comparison.New}
	var missing []string
	for i, id := range ids {
		if (pair[i].OID == "" || pair[i].SummaryOnly) && (i == 0 || id != ids[0]) {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return pair
	}
	commits, _ := repo.CommitObjects(ctx, missing)
	for _, commit := range commits {
		for i, id := range ids {
			if commit.OID == id {
				pair[i] = commit
			}
		}
	}
	return pair
}

// ReadFixedEnds reads the two commits for a page that is opened without the
// ordinary read of its details. Known is a commit that has been read already.
func ReadFixedEnds(ctx context.Context, repo *gitread.Repo, comparison gitread.Comparison, known gitread.Commit) [2]gitread.Commit {
	var pair [2]gitread.Commit
	if repo == nil || !FixedPair(comparison, repo.EmptyTree) {
		return pair
	}
	for i, id := range [2]string{comparison.Old, comparison.New} {
		if known.OID == id {
			pair[i] = known
		}
	}
	return ReadEnds(ctx, repo, comparison, pair)
}
