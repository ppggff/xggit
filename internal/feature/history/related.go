package history

import (
	"context"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

// Related retains reference names, not a frozen set of branch tips. A
// subsequent refresh resolves the same names against fresh repository data.
type Related struct {
	oid, parent string
	names       []string
}

func ReadRelated(ctx context.Context, repo *gitread.Repo, oid string) (Related, error) {
	names, err := repo.ContainingReferences(ctx, oid)
	if err != nil {
		return Related{}, err
	}
	commit, err := repo.Commit(ctx, oid)
	if err != nil {
		return Related{}, err
	}
	parent := repo.EmptyTree
	if len(commit.Parents) > 0 {
		parent = commit.Parents[0]
	}
	return Related{oid: oid, parent: parent, names: names}, nil
}
func (v Related) Empty() bool { return len(v.names) == 0 }
func (v Related) NoMatches(before feature.LifecycleSummary) feature.LifecycleSummary {
	before.Phase, before.References, before.Revision = "no-matches", 0, v.oid
	return before
}
func (v Related) Description(text, short func(string) string) (title, notice string) {
	return text("相关分支") + " · " + short(v.oid), text("包含此提交的本地已知分支/tag；刷新保持引用名称集合") + " · " + v.oid
}
func (s State) WithRelated(v Related) State {
	included := s.Included()
	if included == nil {
		included = map[string]bool{}
	}
	for _, name := range v.names {
		included[name] = true
	}
	return s.WithReferenceMode("selected").WithIncluded(included)
}
func (v Related) Anchor(pair gitread.Comparison) (string, string, gitread.Comparison, []string) {
	pair.New, pair.Old = v.oid, v.parent
	return v.oid, v.oid, pair, []string{v.oid}
}
