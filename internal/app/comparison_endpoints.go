package app

import (
	"context"

	"xggit/internal/gitread"
)

func (p *page) explicitCommitComparison() bool {
	return p.repo != nil && (p.kind == "compare" || p.selected.Len() == 2) && p.comparison.Scope == "" &&
		fixedFileRevision(p.comparison.Old) && fixedFileRevision(p.comparison.New) &&
		p.comparison.Old != p.repo.EmptyTree && p.comparison.New != p.repo.EmptyTree
}

func (p *page) comparisonCommitPair() (pair [2]gitread.Commit) {
	for i, id := range [2]string{p.comparison.Old, p.comparison.New} {
		if p.commit.OID == id {
			pair[i] = p.commit
		}
		for _, commit := range p.comparisonEndpoints {
			if commit.OID == id {
				pair[i] = commit
				break
			}
		}
	}
	return pair
}

func (p *page) comparisonCommit(oid string) gitread.Commit {
	if p.explicitCommitComparison() {
		for _, commit := range p.comparisonCommitPair() {
			if commit.OID == oid {
				return commit
			}
		}
		if state := p.comparisonHistoryObservation(); state != nil && state.Status == "ready" {
			for _, row := range p.comparisonHistory.history.Rows {
				if row.Commit.OID == oid {
					return row.Commit
				}
			}
		}
	}
	return gitread.Commit{}
}

func readComparisonCommitPair(ctx context.Context, repo *gitread.Repo, comparison gitread.Comparison, pair [2]gitread.Commit) [2]gitread.Commit {
	ids := [2]string{comparison.Old, comparison.New}
	var missing []string
	for i, id := range ids {
		if pair[i].OID == "" && (i == 0 || id != ids[0]) {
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
