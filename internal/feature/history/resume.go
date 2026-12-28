package history

import (
	"xggit/internal/gitread"
	"xggit/internal/historyview"
	"xggit/internal/pagekind"
	"xggit/internal/stdwidgets"
)

func (i InputState) SaveForPage(kind pagekind.Kind, current string) SavedInputs {
	v := i.Save()
	if kind == pagekind.Blame {
		v.Path = current
	}
	return v
}

// A file page saved before its first list arrived recorded the path only
// among its inputs.
func SavedPath(kind pagekind.Kind, applied string, inputs SavedInputs) string {
	if kind == pagekind.File && applied == "" {
		return inputs.Path
	}
	return applied
}

// A path or date in a draft is not an applied condition.
func (s State) WithLegacyDraft(inputs SavedInputs, hasInputs, list, file bool) State {
	if !hasInputs || !list {
		return s
	}
	return s.WithDraft(s.Draft().WithFilter(s.LegacyFilter(file, inputs.Path, inputs.Since, inputs.Until)))
}
func (r Range) Resume(repo *gitread.Repo, refs []gitread.Ref, worktrees []gitread.Worktree, limit int) gitread.Query {
	q := r.Resolve(repo, refs, worktrees)
	q.Limit = limit
	return q
}

type ReadingVersions struct{ List, Graph, Conditions uint64 }

func (v SavedReading) WithReport(native historyview.Reading, versions ReadingVersions) SavedReading {
	if native.Version == versions.List {
		v.History = native.Position
	}
	if native.GraphVersion == versions.Graph {
		v.GraphX = native.GraphX
	}
	if native.ConditionVersion == versions.Conditions {
		v.ConditionX, v.ConditionY = native.ConditionX, native.ConditionY
	}
	return v
}
func (s State) RestoreViewport(v SavedReading) State {
	if v.HistoryCursor != "" {
		s = s.Remapped(v.HistoryCursor)
	}
	return s.WithGraphX(v.GraphX)
}
func (s State) AnchorPosition(v SavedReading, top string) stdwidgets.ListPosition {
	position := v.History
	if top != "" {
		for i, id := range s.VisibleIDs() {
			if id == top {
				position.Row = i
				break
			}
		}
	}
	return position
}
