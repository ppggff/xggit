package history

import (
	"reflect"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// VisitChanged compares the applied traversal, not a draft. Reference
// names define a dynamic scope even when its branch tips have advanced.
func (s State) VisitChanged(q gitread.Query, file bool, saved func() (Range, bool)) bool {
	if !reflect.DeepEqual(historyread.FilterQuery(s.query), historyread.FilterQuery(q)) || !reflect.DeepEqual(s.query.Exact, q.Exact) {
		return true
	}
	current := s.AppliedRange(file)
	if !current.Dynamic() {
		return !reflect.DeepEqual(s.query.Tips, q.Tips)
	}
	old, ok := saved()
	return ok && !current.SameScope(old)
}

// RebuildVisit reconstructs the graph and foldability before publication.
// Use the immutable rows directly instead of cloning each parent list.
func (s State) RebuildVisit(rows Series, q gitread.Query, start int, more bool) State {
	s = s.WithSeries(rows).WithQuery(q).WithStart(start).WithMore(more)
	s = s.Rebuilt(s.folds)
	foldIndex := s.FoldIndex()
	s.canFold = make(map[string]bool)
	for i := range s.Len() {
		if s.IsMerge(i) {
			id := s.ID(i)
			s.canFold[id] = foldIndex.CanFold(id)
		}
	}
	return s
}
func (s State) WithVisitWindow(window State) State {
	s = s.WithRowsOf(window).WithQuery(window.query)
	s = s.WithStart(window.Start()).WithMore(window.More())
	return s.WithCanFold(window.canFold).WithFolds(window.folds)
}
func (s State) WithVisitSelection(selected []string, cursor, commit string) State {
	s = s.Clearing().WithRow(-1).WithHiddenCursor("")
	for _, id := range selected {
		s = s.Adding(id)
	}
	return s.Remapped(VisitCursor(cursor, commit))
}

// VisitWindow builds only the data installed by WithVisitWindow. Revealing
// a folded target updates the graph here. The real page reveals its final
// selection once, after the old tasks stop and the visit is committed.
func (s State) VisitWindow(rows Series, q gitread.Query, start int, more bool, commit string) State {
	window := State{}.WithFolds(s.folds).RebuildVisit(rows, q, start, more)
	visible, _ := window.Revealed(commit)
	return visible
}
