package favorites

import (
	"slices"
	"xggit/internal/bookmark"
	"xggit/internal/cmdkernel"
)

// Inverse restores membership. Existing ordering changes are independent.
type Inverse struct{}

func (Inverse) Kind() string   { return string(undoFavorite) }
func (Inverse) Origin() string { return changed }
func (r Inverse) Matches(e cmdkernel.Effect) bool {
	return e.Kind == r.Origin() && FavoriteFact.In(e.Before) != nil && FavoriteFact.In(e.After) != nil
}

func (Inverse) Blocked(xs []bookmark.Bookmark, b bookmark.Bookmark, wasStarred, redo bool) string {
	if (bookmark.Index(xs, b) >= 0) != (wasStarred == redo) {
		return "收藏已变化，无法恢复此操作"
	}
	return ""
}

// Restore is called only after the endpoint check. Recheck membership before
// indexing so a stale caller cannot remove an unrelated value.
func (r Inverse) Restore(xs []bookmark.Bookmark, b bookmark.Bookmark, wasStarred, redo bool, index int) ([]bookmark.Bookmark, bool) {
	if index < 0 || r.Blocked(xs, b, wasStarred, redo) != "" {
		return nil, false
	}
	next := slices.Clone(xs)
	if wasStarred != redo {
		return slices.Insert(next, min(index, len(xs)), b), true
	}
	i := bookmark.Index(xs, b)
	return slices.Delete(next, i, i+1), true
}
