package history

import (
	"reflect"
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// Inverse owns either the complete filter or only the reference scope.
// The scope variant preserves the current query, even after a failed read.
type Inverse struct{ scope bool }

func (r Inverse) Kind() string {
	if r.scope {
		return string(undoScope)
	}
	return string(undoFilter)
}
func (Inverse) Origin() string { return "page.body.ready" }
func (r Inverse) Matches(e cmdkernel.Effect) bool {
	body := feature.BodyFact.In(e.After)
	return e.Kind == r.Origin() && body != nil && body.Kind == "history"
}
func (r Inverse) ScopeOnly() bool { return r.scope }

// Older snapshots included the currently displayed blob revision in Context.
// Ignore only that derived slot; page kind, worktree, frozen tips and query
// checks continue to protect the actual owned fields.
func SameFilter(a, b Filter) bool {
	normalize := func(v Filter) Filter {
		if len(v.Context) >= 3 && (v.Context[0] == "history" || v.Context[0] == "file" || v.Context[0] == "revision") {
			v.Context = slices.Clone(v.Context)
			v.Context[2] = ""
		}
		return v
	}
	return reflect.DeepEqual(normalize(a), normalize(b))
}

// Blocked compares the committed range. Legacy dynamic pages can also
// contain the tips that were resolved at the time of the original command.
func (r Inverse) Blocked(applied, expected Filter, dynamic bool) string {
	if dynamic && len(expected.Context) > 3 {
		expected.Context = expected.Context[:3]
	}
	if r.scope {
		if !dynamic || !SameReferences(applied, expected) {
			return "引用范围已变化，请先恢复原范围"
		}
	} else if !SameFilter(applied, expected) {
		return "筛选条件已变化，请先恢复原条件"
	}
	return ""
}

func (r Inverse) Query(s State, target Filter, tips []string, batch int) gitread.Query {
	q := target.Query
	if r.scope {
		q = s.query
	}
	q.Tips, q.Skip, q.Limit = tips, 0, batch
	return q.Clone()
}

func (r Inverse) Requested(current, target Filter) Filter {
	if !r.scope {
		return target.Clone()
	}
	current.ReferenceMode = target.ReferenceMode
	current.Included, current.Hidden = ActiveFlags(target.Included), ActiveFlags(target.Hidden)
	return current
}

// Install runs with the successful read. Keep the range already resolved by
// that read and only change draft fields still owned by the old query.
func (r Inverse) Install(s State, target Filter) State {
	if !r.scope {
		s.draft = s.draft.Restore(s.Query(), target.Query)
		q := target.Query
		q.Tips, q.Skip, q.Limit = s.query.Tips, s.query.Skip, s.query.Limit
		s.query = q.Clone()
		s.follow = q.Follow
	}
	s.included, s.hidden = ActiveFlags(target.Included), ActiveFlags(target.Hidden)
	s.referenceMode = target.ReferenceMode
	return s
}

const UnavailableHistory = "目标历史不可用或正在加载"

func (r Inverse) CheckReplay(s State, p FilterPage, before, after Filter, redo bool) string {
	expected := after
	if redo {
		expected = before
	}
	if r.scope {
		return r.Blocked(s.Baseline(p), expected, s.PageReferences(p.Kind))
	}
	return r.Blocked(s.DisplayedFilter(p), expected, s.PageReferences(p.Kind))
}
func (r Inverse) BindFilter(t *cmdkernel.Target, f Filter) string {
	if !r.scope {
		return cmdkernel.Key(f)
	}
	scope := SummarizeScope(f.Included, f.Hidden, f.ReferenceMode)
	ScopeFact.Set(t, &scope)
	return scope.Key
}
func (r Inverse) Replay(s State, kind pagekind.Kind, before, after Filter, redo bool, batch int, repo *gitread.Repo, refs []gitread.Ref, trees []gitread.Worktree) (Filter, gitread.Query) {
	target := before
	if redo {
		target = after
	}
	var tips []string
	if s.PageReferences(kind) {
		tips = ReferenceTips(repo, refs, trees, target.ReferenceMode, target.Included, target.Hidden)
	} else {
		tips = s.Tips()
	}
	return target, r.Query(s, target, tips, batch)
}
