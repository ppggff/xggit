package discussion

import (
	"context"
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
)

type BranchIndex struct {
	key     string
	ready   bool
	err     string
	matches map[string]bool
}

func PendingIndex(key string) BranchIndex     { return BranchIndex{key: key} }
func (b BranchIndex) Key() string             { return b.key }
func (b BranchIndex) Ready() bool             { return b.ready }
func (b BranchIndex) Issue() string           { return b.err }
func (b BranchIndex) Matches(oid string) bool { return b.matches[oid] }

// BranchRead holds exactly the published entries at preparation. It does
// not consult the mutable projection while the repository is being read.
type BranchRead struct{ entries []collaboration.Entry }

func (c *Projection) BranchRead() BranchRead { return BranchRead{c.listEntries()} }
func (input BranchRead) Read(ctx context.Context, repo *gitread.Repo, key, branch string) BranchIndex {
	entries := input.entries
	matches := map[string]bool{}
	seen := map[string]bool{}
	issue := ""
	for _, e := range entries {
		oid := e.Anchor.OID
		if oid == "" || seen[oid] {
			continue
		}
		seen[oid] = true
		refs, err := repo.ContainingReferences(ctx, oid)
		if err != nil {
			issue = "部分评论的提交已不可读取，已保留其余匹配结果"
			continue
		}
		for _, ref := range refs {
			if ref == branch {
				matches[oid] = true
			}
		}
	}
	return BranchIndex{key: key, ready: true, err: issue, matches: matches}
}

// BranchKey names the exact displayed entries, repository and configured
// reader. It carries no task binding and performs no Git operation.
func BranchKey(branch string, refs []gitread.Ref, anchor string, repo *gitread.Repo, source string, executor gitread.Executor, err error, epoch uint64) string {
	return cmdkernel.Key([]any{branch, refs, anchor, repo.Location(), repo.Identity(), source, executor, fmt.Sprint(err), epoch})
}
