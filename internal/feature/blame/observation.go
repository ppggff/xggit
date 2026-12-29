package blame

import (
	"iter"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
	"xggit/internal/tablecolumns"
)

func PageColumns(kind pagekind.Kind, columns tablecolumns.Columns) *feature.ColumnsState {
	if kind != pagekind.Blame {
		return nil
	}
	return feature.NewColumnsState(columns)
}

// PageNavigation describes the currently selected line under the two
// displayed versions and at most one matching open-commit execution.
func (s State) PageNavigation(kind pagekind.Kind, versions func() (string, string), openings iter.Seq2[string, string]) *Navigation {
	if kind != pagekind.Blame {
		return nil
	}
	v := s.Navigation(versions())
	for commit, request := range openings {
		v.OpeningCommit, v.OpenRequestID = commit, request
		break
	}
	return v
}
