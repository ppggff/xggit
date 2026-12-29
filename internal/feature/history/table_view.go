package history

import (
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/pagekind"
	"xggit/internal/workspacesnapshot"
)

// ListProjection is a transient row description. The shared marks and the
// sorted selected IDs are borrowed from an immutable publication only for
// building that frame. No repository or live page is retained.
type ListProjection struct {
	Layout         Table
	Shared         map[string]bool
	Key, Mode      string
	Fixed, Partial bool
}
type TableView struct {
	ListProjection
	Unfiltered int
	Find       FindResult
	Selected   []string
	Cursor     string
	cursorRow  int
}

func (s State) List(key string) ListProjection { return ListProjection{Layout: s.Table(), Key: key} }
func (s State) Listed(index *graph.CommitIndex, oid string) (int, *gitread.Commit) {
	row, ok := index.Lookup(oid)
	if !ok {
		return -1, nil
	}
	co := s.VisibleCommit(row)
	return row, &co
}
func ComparisonList(layout graph.Layout, shared map[string]bool, key, mode string, fixed, partial bool) ListProjection {
	return ListProjection{Layout: ComparisonTable(layout), Shared: shared, Key: key, Mode: mode, Fixed: fixed, Partial: partial}
}
func (v ListProjection) Local() bool { return v.Mode != "" }
func (v ListProjection) History(s State, selection []string) TableView {
	return TableView{ListProjection: v, Unfiltered: v.Layout.Len(), Selected: selection, Cursor: s.Cursor(), cursorRow: s.Row()}
}
func (v ListProjection) Filtered(find workspacesnapshot.AppListFind, results FindResult) ListProjection {
	if !v.Local() || find.Enabled || results.Query() == "" {
		return v
	}
	v.Layout = results.Filtered(v.Layout)
	v.Key = cmdkernel.Key([]string{v.Key, results.Query()})
	return v
}
func (v ListProjection) Comparison(f workspacesnapshot.AppListFind, found FindResult, cursor string, pair gitread.Comparison, visiting bool, current string) TableView {
	t := TableView{ListProjection: v.Filtered(f, found), Find: found, Unfiltered: v.Layout.Len(), Cursor: cursor}
	if v.Fixed {
		t.Cursor = ""
	}
	if visiting {
		t.Cursor = current
	}
	// A comparison may hide one or both endpoints. Only visible rows
	// participate in selection and relative navigation, even during inspection.
	t.cursorRow = -1
	for i := range t.Layout.Len() {
		id := t.Layout.ID(i)
		if id == t.Cursor {
			t.cursorRow = i
		}
		selected := id == pair.Old || id == pair.New
		if visiting {
			selected = id == t.Cursor
		}
		if selected {
			t.Selected = append(t.Selected, id)
		}
	}
	if t.cursorRow < 0 {
		t.Cursor = ""
	}
	return t
}

func (t TableView) Window(kind pagekind.Kind, s State, index *gitread.HistoryIndex) *Window {
	if t.Mode == "" {
		return WindowFor(kind, s, index)
	}
	w := &Window{Loaded: t.Layout.Len(), TotalKnown: !t.Partial}
	if w.TotalKnown {
		w.Total = w.Loaded
	}
	return w
}

func (t TableView) IsSelected(id string) bool {
	if t.Mode != "" {
		return slices.Contains(t.Selected, id)
	}
	_, ok := slices.BinarySearch(t.Selected, id)
	return ok
}

func (t TableView) AdjacentCommit(previous bool) string {
	rows := t.Layout
	i := t.cursorRow
	if i < 0 && previous && t.Mode != "" {
		i = rows.Len()
	}
	if previous {
		i--
	} else {
		i++
	}
	if i < 0 || i >= rows.Len() {
		return ""
	}
	return rows.ID(i)
}

func (v ListProjection) ClearCriteria(find workspacesnapshot.AppListFind) bool {
	return !v.Local() && !find.Enabled
}
func (v ListProjection) FindRows(find workspacesnapshot.AppListFind, previous FindResult, e Enrichment, index *gitread.HistoryIndex, completed func() (string, *Matches)) (result FindResult, cache bool) {
	if !v.Local() && find.Enabled {
		key, matched := completed()
		if r, done := ResolvedResult(find, v.Key, key, matched); done {
			return r, false
		}
	}
	var blocks Messages
	if e.Current(index) {
		blocks = e.Blocks()
	}
	return previous.Search(v.Layout, v.Key, find, v.Local(), blocks), true
}
