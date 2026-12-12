package app

import (
	"context"

	"xggit/internal/gitread"
)

func (p *page) explicitCommitComparison() bool {
	return p.comparisonInspection == nil && p.repo != nil && (p.kind == "compare" || p.selected.Len() == 2) && p.comparison.Scope == "" &&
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
	if oid != "" {
		_, pair, paired := p.comparisonListPair()
		if paired {
			for _, commit := range pair {
				if commit.OID == oid {
					return commit
				}
			}
		}
	}
	return p.comparisonListCommit(oid)
}

func (p *page) comparisonListCommit(oid string) gitread.Commit {
	if oid == "" {
		return gitread.Commit{}
	}
	list := p.historyListProjection()
	if list.mode == "" {
		return gitread.Commit{}
	}
	find := p.comparisonFind
	list = p.filteredHistoryList(list, find, p.findInHistoryList(list, find))
	for _, row := range list.layout.Rows {
		if row.Commit.OID == oid {
			return *row.Commit
		}
	}
	return gitread.Commit{}
}

func readComparisonCommitPair(ctx context.Context, repo *gitread.Repo, comparison gitread.Comparison, pair [2]gitread.Commit) [2]gitread.Commit {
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
