package favorites

import (
	"errors"
	"maps"
	"xggit/internal/bookmark"
)

// Replacement preserves the settings snapshot until the command commits.
// The changed list is already detached from preferences by its command.
func Replacement(stars map[string][]bookmark.Bookmark, repo string, list []bookmark.Bookmark) map[string][]bookmark.Bookmark {
	next := maps.Clone(stars)
	if next == nil {
		next = map[string][]bookmark.Bookmark{}
	}
	next[repo] = list
	return next
}

// Stage pairs a preference change with the matching detached session.
// Only the two projections are supplied here. Storage and publication
// remain at the original command boundary.
func Stage(index, count int, pending, arranged bool, remember, order func(int)) error {
	if index < 0 || index >= count {
		return errors.New("原收藏仓库未包含在快照")
	}
	if pending {
		remember(index)
	}
	if arranged {
		order(index)
	}
	return nil
}
func (Inverse) Snapshot(index, count int) error {
	if index < 0 || index >= count {
		return errors.New("original inverse session missing from snapshot")
	}
	return nil
}
