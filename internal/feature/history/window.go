package history

import (
	"iter"
	"slices"

	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/rowset"
)

// Selection provides no editing path into a published set.
type Selection struct{ rows rowset.Set[string] }

func (v Selection) Has(id string) bool         { return v.rows.Has(id) }
func (v Selection) Len() int                   { return v.rows.Len() }
func (v Selection) All() iter.Seq[string]      { return v.rows.All() }
func (v Selection) Revision() uint64           { return v.rows.Revision() }
func (v Selection) Sorted() []string           { return v.rows.Sorted() }
func (v Selection) Is(ids []string) bool       { return v.rows.Is(ids) }
func (s State) Selected() Selection            { return Selection{s.selected} }
func (s State) WithSelected(v Selection) State { s.selected = v.rows; return s }
func (s State) WithoutSelection() State        { s.selected = rowset.Set[string]{}; return s }
func (s State) Adding(id string) State {
	if !s.selected.Has(id) {
		s.selected = s.selected.Edited(func(rows *rowset.Set[string]) { rows.Add(id) })
	}
	return s
}
func (s State) Removing(id string) State {
	if s.selected.Has(id) {
		s.selected = s.selected.Edited(func(rows *rowset.Set[string]) { rows.Remove(id) })
	}
	return s
}
func (s State) Selecting(ids []string) State { s.selected.Replace(ids); return s }
func (s State) Clearing() State              { return s.Selecting(nil) }

func detached(c gitread.Commit) gitread.Commit { c.Parents = slices.Clone(c.Parents); return c }
func detachedCommits(cs []gitread.Commit) []gitread.Commit {
	cs = slices.Clone(cs)
	for i := range cs {
		cs[i] = detached(cs[i])
	}
	return cs
}

func (s State) Len() int                              { return len(s.commits) }
func (s State) Loaded() bool                          { return s.commits != nil }
func (s State) ID(i int) string                       { return s.commits[i].OID }
func (s State) Commit(i int) gitread.Commit           { return detached(s.commits[i]) }
func (s State) Commits() []gitread.Commit             { return detachedCommits(s.commits) }
func (s State) WithCommits(cs []gitread.Commit) State { s.commits = detachedCommits(cs); return s }
func (s State) Visible() int {
	if s.graph == nil {
		return 0
	}
	return len(s.graph.Rows)
}
func (s State) Lanes() int {
	if s.graph == nil {
		return 0
	}
	return s.graph.Lanes
}
func (s State) VisibleID(i int) string             { return s.graph.Rows[i].Commit.OID }
func (s State) VisibleCommit(i int) gitread.Commit { return detached(*s.graph.Rows[i].Commit) }
func (s State) HiddenCount(i int) int              { return s.graph.HiddenCount(i) }
func (s State) VisibleIDs() iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		for i := range s.Visible() {
			if !yield(i, s.VisibleID(i)) {
				return
			}
		}
	}
}
func (s State) All() iter.Seq2[int, gitread.Commit] {
	return func(yield func(int, gitread.Commit) bool) {
		for i := range s.commits {
			if !yield(i, s.Commit(i)) {
				return
			}
		}
	}
}

func copyLayout(v graph.Layout) graph.Layout {
	v = v.CloneRows()
	for i, r := range v.Rows {
		if r.Commit != nil {
			c := detached(*r.Commit)
			v.Rows[i].Commit = &c
		}
	}
	return v
}

func (s State) Graph() graph.Layout {
	if s.graph == nil {
		return graph.Layout{}
	}
	return copyLayout(*s.graph)
}
func (s State) WithGraph(v graph.Layout) State { layout := copyLayout(v); s.graph = &layout; return s }

// Keys compare backing generations without exposing writable pointers.
type CommitKey struct{ first *gitread.Commit }
type RowsKey struct{ first *graph.Row }

func (s State) CommitKey() CommitKey {
	if len(s.commits) == 0 {
		return CommitKey{}
	}
	return CommitKey{&s.commits[0]}
}
func (s State) RowsKey() RowsKey {
	if s.Visible() == 0 {
		return RowsKey{}
	}
	return RowsKey{&s.graph.Rows[0]}
}
func (s State) RowIndex() *graph.CommitIndex {
	if s.graph == nil {
		return graph.Layout{}.RowIndex()
	}
	return s.graph.RowIndex()
}

// AddingAll preserves the revision of a sequence of individual additions.
func (s State) AddingAll(ids []string) State {
	s.selected = s.selected.Edited(func(next *rowset.Set[string]) {
		for _, id := range ids {
			next.Add(id)
		}
	})
	return s
}
func (s State) IsMerge(i int) bool { return len(s.commits[i].Parents) == 2 }

func (s State) Cursor() string {
	if s.row >= 0 && s.row < s.Visible() {
		return s.VisibleID(s.row)
	}
	return s.hiddenGraphCursor
}

// Remapped preserves a hidden selection across a fold or a restore.
func (s State) Remapped(id string) State {
	s.row, s.hiddenGraphCursor = -1, ""
	for i, oid := range s.VisibleIDs() {
		if oid == id {
			s.row = i
			return s
		}
	}
	for i := range s.commits {
		if s.commits[i].OID == id {
			s.hiddenGraphCursor = id
			break
		}
	}
	return s
}

// Lookup scans the full traversal, including folded commits. Detach just the
// requested record; an availability question need not copy the whole list.
func (s State) Lookup(id string) (gitread.Commit, bool) {
	for i := range s.commits {
		if s.commits[i].OID == id {
			return s.Commit(i), true
		}
	}
	return gitread.Commit{}, false
}

// Preferred keeps the current commit when still present and counts the
// selected records in the new window without copying all parent lists.
func (s State) Preferred(id string) (gitread.Commit, int) {
	chosen, count := 0, 0
	for i := range s.commits {
		if s.selected.Has(s.commits[i].OID) {
			count++
		}
		if s.commits[i].OID == id {
			chosen = i
		}
	}
	return s.Commit(chosen), count
}

func (s State) AfterDetailCancellation() State { return s.Clearing().WithRow(-1) }
