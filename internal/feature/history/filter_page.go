package history

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

// FilterPage supplies only the page identity used in a history inverse.
// The inspected blob is not the owner of a history query.
type FilterPage struct {
	Kind             pagekind.Kind
	Worktree, Source string
}

func (s State) CurrentFilter(p FilterPage) Filter {
	q := s.query
	q.Follow = s.follow
	if p.Kind.Traits().List == pagekind.Commits {
		p.Source = ""
	}
	scope := []string{string(p.Kind), p.Worktree, p.Source}
	if p.Kind.Traits().ScopedHistory && !s.PageReferences(p.Kind) {
		scope = append(scope, s.query.Tips...)
	}
	return Filter{ReferenceMode: s.referenceMode, Context: scope, Query: historyread.FilterQuery(q), Included: ActiveFlags(s.included), Hidden: ActiveFlags(s.hidden)}
}

// SubmittedFilter preserves the checkpoint's distinction between an absent
// filter and a present filter with no active references.
func SubmittedFilter(f *Filter) *Filter {
	if f == nil {
		return nil
	}
	return &Filter{ReferenceMode: f.ReferenceMode, Context: append([]string(nil), f.Context...), Query: f.Query.Clone(), Included: ActiveFlags(f.Included), Hidden: ActiveFlags(f.Hidden)}
}

func InstalledFilter(q gitread.Query, requested Filter) Filter {
	requested.Query = historyread.FilterQuery(q)
	return requested
}

// A canceled or failed scope change must never become an applied baseline.
func (s State) Baseline(p FilterPage) Filter {
	if s.appliedFilter == nil {
		return s.CurrentFilter(p)
	}
	v := *SubmittedFilter(s.appliedFilter)
	if v.ReferenceMode == "" {
		v.ReferenceMode = s.referenceMode
	}
	return v
}
func (s State) DisplayedFilter(p FilterPage) Filter {
	v := s.CurrentFilter(p)
	if s.appliedFilter != nil {
		applied := s.appliedFilter
		if applied.ReferenceMode != "" {
			v.ReferenceMode = applied.ReferenceMode
		}
		v.Included, v.Hidden = ActiveFlags(applied.Included), ActiveFlags(applied.Hidden)
	}
	return v
}

func ReferenceVersion(token, head, branch string, stashes []gitread.Ref) string {
	return cmdkernel.Key([]any{token, head, branch, stashes})
}

// Only old checkpoints lack an applied scope. The query path can likewise
// have been recorded solely as a legacy input field.
func (s State) SavedRange(kind pagekind.Kind, q gitread.Query, inputs SavedInputs, applied *Filter, mode string, included, hidden map[string]bool, file bool) Range {
	if applied == nil && mode != "" {
		applied = &Filter{ReferenceMode: mode, Included: included, Hidden: hidden}
	}
	q.Path = SavedPath(kind, q.Path, inputs)
	return s.RangeFor(q, applied, file)
}
