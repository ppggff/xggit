package history

import (
	"context"
	"maps"

	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// Range pairs the installed traversal with the reference names used to
// build it. A background request retains the original query and names.
type Range struct {
	query            gitread.Query
	mode             string
	included, hidden map[string]bool
}

func (s State) AppliedRange(file bool) Range { return s.traversal(s.query, s.appliedFilter, file) }
func (s State) RangeFor(q gitread.Query, scope *Filter, file bool) Range {
	return s.traversal(q.Clone(), cloneFilter(scope), file)
}
func (s State) traversal(q gitread.Query, scope *Filter, file bool) Range {
	r := Range{q, s.referenceMode, s.included, s.hidden}
	if scope != nil {
		r.mode, r.included, r.hidden = scope.ReferenceMode, scope.Included, scope.Hidden
	}
	if file {
		r.mode = "fixed"
	}
	return r
}
func AllReferences() Range                { return Range{mode: "all"} }
func (r Range) Query() gitread.Query      { return r.query.Clone() }
func (r Range) Mode() string              { return r.mode }
func (r Range) Included() map[string]bool { return maps.Clone(r.included) }
func (r Range) Hidden() map[string]bool   { return maps.Clone(r.hidden) }
func (r Range) Dynamic() bool             { return r.mode == "all" || r.mode == "selected" }
func (r Range) Starting(q gitread.Query, limit int) Range {
	r.query = q.Clone()
	r.query.Skip, r.query.Limit = 0, limit
	return r
}
func (r Range) Resolve(repo *gitread.Repo, refs []gitread.Ref, worktrees []gitread.Worktree) gitread.Query {
	q := r.Query()
	if r.Dynamic() {
		q.Tips = ReferenceTips(repo, refs, worktrees, r.mode, r.included, r.hidden)
	}
	return q
}
func (s State) ReferenceTips(repo *gitread.Repo, refs []gitread.Ref, worktrees []gitread.Worktree) []string {
	return ReferenceTips(repo, refs, worktrees, s.referenceMode, s.included, s.hidden)
}
func ReferenceTips(repo *gitread.Repo, refs []gitread.Ref, worktrees []gitread.Worktree, mode string, included, hidden map[string]bool) []string {
	var out []string
	seen := map[string]bool{}
	add := func(id string) {
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	for _, r := range refs {
		if !r.IsCommit() || hidden[r.Name] || mode == "selected" && !included[r.Name] {
			continue
		}
		add(r.OID)
	}
	if mode != "selected" {
		for _, w := range worktrees {
			add(w.Head)
		}
		add(repo.Head)
	}
	return out
}

// Independent queries discard the metadata. A successful location publishes
// it with the index so branch badges and future reads use those same tips.
func (r Range) Refreshed(ctx context.Context, repo *gitread.Repo) (gitread.Query, *historyread.Repository, error) {
	r.query.Skip = 0
	if !r.Dynamic() {
		return r.Query(), nil, nil
	}
	refs, trees, stashes, err := repo.ReadMetadata(ctx)
	if err != nil {
		return gitread.Query{}, nil, err
	}
	fresh := &historyread.Repository{Location: repo.Location(), Repo: repo, Refs: refs, Worktrees: trees, Stashes: stashes}
	return r.Resolve(repo, refs, trees), fresh, nil
}
func (r Range) SameScope(other Range) bool {
	return r.mode == other.mode && maps.Equal(r.included, other.included) && maps.Equal(r.hidden, other.hidden)
}
func SameReferences(a, b Filter) bool {
	return a.ReferenceMode == b.ReferenceMode && maps.Equal(ActiveFlags(a.Included), ActiveFlags(b.Included)) && maps.Equal(ActiveFlags(a.Hidden), ActiveFlags(b.Hidden))
}

func (r Range) FirstPage(repo *gitread.Repo, refs []gitread.Ref, trees []gitread.Worktree, limit int) gitread.Query {
	q := r.Resolve(repo, refs, trees)
	q.Skip, q.Limit = 0, limit
	return q
}
