package history

import (
	"slices"

	"xggit/internal/gitread"
)

// Criteria exposes just the scalar query settings. Scrolling and asking
// about command availability never copy the exact list of revisions.
type Criteria struct {
	Order, Text, Kind, Path, Since, Until string
	Follow, Regexp                        bool
	Skip, Limit                           int
}

func (s State) Criteria() Criteria {
	q := s.query
	return Criteria{q.Order, q.Text, q.Kind, q.Path, q.Since, q.Until, q.Follow, q.Regexp, q.Skip, q.Limit}
}
func (s State) TipCount() int                    { return len(s.query.Tips) }
func (s State) Tip(i int) string                 { return s.query.Tips[i] }
func (s State) Tips() []string                   { return slices.Clone(s.query.Tips) }
func (s State) Filters() []gitread.HistoryFilter { return slices.Clone(s.query.Filters) }
func (s State) ExactCount() int                  { return len(s.query.Exact) }
func (s State) HasAppliedFilter() bool           { return s.appliedFilter != nil }
func (s State) Terms() []gitread.HistoryTerm     { return s.query.Terms() }
func (s State) SearchLabel() string              { return s.query.SearchLabel() }
func (s State) Includes(name string) bool        { return s.included[name] }
func (s State) Excludes(name string) bool        { return s.hidden[name] }
func (s State) IncludedCount() int               { return len(s.included) }
func (s State) HiddenCountRefs() int             { return len(s.hidden) }
func (s State) Folded(id string) bool            { return s.folds[id] }
func (s State) Foldable(id string) bool          { return s.canFold[id] }
func (s State) FoldableCount() int {
	n := 0
	for _, v := range s.canFold {
		if v {
			n++
		}
	}
	return n
}
func (s State) QueryMatches(v gitread.Query) bool { return SameQuery(s.query, v) }

func SameQuery(a, b gitread.Query) bool {
	// The complete state distinguishes null from [] and observes array
	// order. Compare every value, including edits to an existing slice.
	return a.Order == b.Order && a.Skip == b.Skip && a.Limit == b.Limit &&
		a.Text == b.Text && a.Kind == b.Kind && a.Path == b.Path &&
		a.Since == b.Since && a.Until == b.Until && a.Follow == b.Follow && a.Regexp == b.Regexp &&
		(a.Exact == nil) == (b.Exact == nil) && (a.Tips == nil) == (b.Tips == nil) &&
		(a.Filters == nil) == (b.Filters == nil) && slices.Equal(a.Filters, b.Filters) &&
		slices.Equal(a.Tips, b.Tips) && slices.Equal(a.Exact, b.Exact)
}

// FilterKey is the installed baseline identity, not its detached contents.
type FilterKey struct{ filter *Filter }

func (s State) FilterKey() FilterKey { return FilterKey{s.appliedFilter} }

// LimitedQuery detaches only lists the caller can actually keep.
func (s State) LimitedQuery(filters, ids int) (gitread.Query, bool) {
	q, ok := s.query.LimitLists(filters, ids)
	return q.Clone(), ok
}

// ReplayQuery restores both the applied history request and its draft on
// a new page without issuing an edit or repeating the original submission.
func (s State) ReplayQuery(q gitread.Query) State {
	s = s.WithQuery(q)
	return s.WithDraft(s.Draft().Show(s.Query())).WithFollow(s.Criteria().Follow)
}
