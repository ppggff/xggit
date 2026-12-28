package pages

import (
	"xggit/internal/pagekind"
)

type OpeningFacts struct {
	RestoreUnfinished, RestorePending, Reading, Covered bool
	DetailPending, ModuleBody, Regexp                   bool
	EmptyTree                                           string
	Row, Visible, Selected, SearchMarks                 int
}

// History selection may scan the visible commits. Only ask for it on a
// history page, never on an unrelated page or for a search result.
func (s State) OpeningConditions(v OpeningFacts, historyMarked func() bool) Conditions {
	search := s.kind == pagekind.Search
	history := s.kind.Traits().List == pagekind.Commits
	marked := search && v.SearchMarks > 0 || !search && history && historyMarked()
	return Conditions{
		RestoreUnfinished: v.RestoreUnfinished, RestorePending: v.RestorePending, Reading: v.Reading, Covered: v.Covered,
		DetailPending: v.DetailPending, Module: s.file.Mode == "160000" || v.ModuleBody, CurrentPath: s.currentPath, EmptyTree: v.EmptyTree,
		Search: search, History: history, HistoryRow: v.Row >= 0 && v.Row < v.Visible,
		Marked: marked, Pair: v.Selected == 2 && s.target.Comparison.New != "" && s.target.Comparison.Old != "", Regexp: v.Regexp,
	}
}

// Availability probes and command preparation run the same validation.
// Only a successful, bound command accepts the prepared result.
func Capture[T any](bound bool, prepare func() (T, error), save func(T)) error {
	value, err := prepare()
	if err == nil && bound {
		save(value)
	}
	return err
}
