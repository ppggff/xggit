package app

import (
	"context"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

func fixedCommitPair(repo *gitread.Repo, c gitread.Comparison) bool {
	return repo != nil && c.Scope == "" && historyread.FixedRevision(c.Old) && historyread.FixedRevision(c.New) && c.Old != repo.EmptyTree && c.New != repo.EmptyTree
}

// Direct opens and recent reconstruction skip the ordinary detail loader.
// Reuse a verified commit if one was already read in this operation.
func readFixedEndpoints(ctx context.Context, repo *gitread.Repo, c gitread.Comparison, known gitread.Commit) [2]gitread.Commit {
	var pair [2]gitread.Commit
	if !fixedCommitPair(repo, c) {
		return pair
	}
	for i, id := range [2]string{c.Old, c.New} {
		if known.OID == id {
			pair[i] = known
		}
	}
	return readComparisonCommitPair(ctx, repo, c, pair)
}

func (p *page) installComparisonEndpoints(pair [2]gitread.Commit) {
	if pair[0].OID == "" && pair[1].OID == "" {
		return
	}
	p.comparisonEndpoints = pair
	if p.kind == pagekind.Compare && p.comparisonInspection == nil && pair[1].OID != "" && pair[1].OID == p.Comparison.New {
		p.pageState = p.withCommit(pair[1])
	}
}

func (p *page) explicitCommitComparison() bool {
	return p.comparisonInspection == nil && (p.kind == pagekind.Compare || p.selected.Len() == 2) && fixedCommitPair(p.repo, p.Comparison)
}

func (p *page) comparisonCommitPair() (pair [2]gitread.Commit) {
	for i, id := range [2]string{p.Comparison.Old, p.Comparison.New} {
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
	if !p.hasComparisonTable() {
		return gitread.Commit{}
	}
	list := p.displayedHistory()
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
