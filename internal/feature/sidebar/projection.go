package sidebar

import (
	"iter"
	"maps"
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Folds is a detached view of normal and filtered expansion. Snapshots
// used by commands can be changed without modifying the cached rows.
type Folds struct {
	Collapsed, FilterCollapsed map[string]bool
	Filtered                   bool
}

func (v Folds) Closed(key string) bool {
	if v.Filtered {
		return v.FilterCollapsed[key]
	}
	return v.Collapsed[key]
}

// Projection stores the row data of a single page. Reading position and
// requested cursor never become part of the reusable row key.
type Projection struct {
	key        string
	labelFocus map[int]int
	rows       []Row
	folds      Folds
}

func (p Projection) Key() string            { return p.key }
func (p Projection) Closed(key string) bool { return p.folds.Closed(key) }
func (p Projection) LabelFocus(i int) int   { return p.labelFocus[i] }
func (p Projection) AllCollapsed() bool     { return AllCollapsed(p.rows, p.folds) }
func (p Projection) Collapsed() ([]string, []string) {
	return EnabledKeys(p.folds.Collapsed), EnabledKeys(p.folds.FilterCollapsed)
}

// RowList retains an immutable snapshot for a mounted view. No accessor
// hands out a writable slice. Commands receive separate rows and maps.
type RowList struct{ rows []Row }

func RowsOf(rows []Row) RowList                 { return RowList{slices.Clone(rows)} }
func (list RowList) Len() int                   { return len(list.rows) }
func (list RowList) At(i int) Row               { return list.rows[i] }
func (list RowList) CursorIndex(key string) int { return CursorIndex(list.rows, key) }
func (list RowList) All() iter.Seq2[int, Row]   { return slices.All(list.rows) }
func (p Projection) List() RowList              { return RowList{p.rows} }
func (p Projection) Snapshot() ([]Row, Folds) {
	return slices.Clone(p.rows), Folds{maps.Clone(p.folds.Collapsed), maps.Clone(p.folds.FilterCollapsed), p.folds.Filtered}
}
func (p Projection) Describe(s State, remotes []string) Display {
	return DescribeSidebar(s, remotes, p.rows)
}
func (p Projection) Page(s State, remotes []string, token string) *PageReport {
	return PageState(s, remotes, p.rows, token)
}

// The page can point at a different worktree from its owner. The key
// uses the same page repository as the displayed reference set.
func (in Source) rowKey(refs string, repo *gitread.Repo, hashLength int) string {
	var scope any
	switch in.State.Scope() {
	case References:
		scope = in.Membership.Visible()
	case Selected:
		if in.Dynamic {
			scope = in.ReferenceMode
		}
	}
	return cmdkernel.Key([]any{refs, repo.Path, repo.Head, repo.Branch, repo.Capability(gitread.CapWorkingTree).Available,
		in.State.WithCursor(""), in.Included, in.Hidden, scope, in.Stars, in.Recent, in.Stashes, in.Modules, hashLength})
}
func (in Source) Project(cached Projection, refs string, repo *gitread.Repo, hashLength int, build func() ([]Row, State)) Projection {
	key := in.rowKey(refs, repo, hashLength)
	if cached.key == key {
		return cached
	}
	rows, state := build()
	return Projection{key: key, rows: rows, labelFocus: BranchLabelFocus(rows, in.State.Filter()),
		folds: Folds{state.Collapsed(), state.FilterCollapsed(), in.State.Filter() != ""}}
}

// Binding identifies a live mount. The cursor changes the command token
// even when the underlying row projection stays valid.
type Binding struct {
	Run             string
	Epoch, Instance uint64
	Mount           string
	Repository      *gitread.Repo
	Cursor          string
}

func (p Projection) Token(v Binding) string {
	r := v.Repository
	if r == nil {
		return ""
	}
	return cmdkernel.Key([]any{v.Run, v.Epoch, v.Mount, v.Instance, r.Identity(), r.Path, r.Head, p.key, v.Cursor})
}
func AllCollapsed(rows []Row, view Folds) bool {
	found := false
	for _, r := range rows {
		if r.Header || r.Folder {
			found = true
			if !view.Closed(r.Target) {
				return false
			}
		}
	}
	return found
}

type DirectoryState struct {
	Key      string `json:"key"`
	Expanded bool   `json:"expanded"`
}

func (p Projection) Directories() []DirectoryState {
	out := []DirectoryState{}
	for _, row := range p.rows {
		if row.Header || row.Folder {
			out = append(out, DirectoryState{Key: RowKey(row), Expanded: !p.folds.Closed(row.Target)})
		}
	}
	return out
}
