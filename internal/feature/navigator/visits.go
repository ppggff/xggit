package navigator

import (
	"slices"
	"xggit/internal/workspacesnapshot"
)

// SavedTrail keeps the saved order and selection independently of the live page roster.
type SavedTrail[P any] struct {
	Visits []P
	Index  int
}

func (t SavedTrail[P]) Wire(visits []workspacesnapshot.AppSavedPage) workspacesnapshot.AppSavedTrail {
	return workspacesnapshot.AppSavedTrail{Visits: visits, Index: t.Index}
}
func ReadTrail[P any](wire workspacesnapshot.AppSavedTrail, visits []P) SavedTrail[P] {
	return SavedTrail[P]{Visits: visits, Index: wire.Index}
}

// CaptureTrail checkpoints the active visit exactly as when leaving it,
// without modifying the trail. Retain every other visit's frozen values.
func CaptureTrail[O comparable, P, W any](n Trail[O, ReadingStop[O, P, W]], current O, capture func(O, *P) *P, live func(ReadingStop[O, P, W], Stop[O]) P) SavedTrail[P] {
	out := SavedTrail[P]{Index: n.Index()}
	if n.Len() > 0 {
		out.Visits = make([]P, 0, n.Len())
	}
	for i := range n.Len() {
		v := n.At(i)
		saved := v.Saved
		if i == out.Index {
			saved = v.currentSnapshot(current, capture)
		}
		if saved != nil {
			out.Visits = append(out.Visits, *saved)
			continue
		}
		stop := v.Stop()
		stop.Query.Skip = stop.Start
		out.Visits = append(out.Visits, live(v, stop))
	}
	return out
}
func VisitCursor(cursor, commit string) string {
	if cursor != "" {
		return cursor
	}
	return commit
}

// RebindTrail admits worktree-only pages as well as tabs. The first matching
// page identity wins. RestoreTrail handles pruning and the selection index.
func RebindTrail[O comparable, V Visit[O], P any](t SavedTrail[P], pages []O, work map[string]O, identity func(O) string, owner func(P) string, bind func(O, P) V) Trail[O, V] {
	for _, p := range work {
		if !slices.Contains(pages, p) {
			pages = append(pages, p)
		}
	}
	return RestoreTrail[O](t.Visits, t.Index, func(saved P) (V, bool) {
		id := owner(saved)
		for _, page := range pages {
			if identity(page) == id {
				return bind(page, saved), true
			}
		}
		var zero V
		return zero, false
	})
}
