package navigator

import (
	"xggit/internal/bookmark"
)

type CommitScope uint8

const (
	SavedOnly CommitScope = iota
	Searchable
	Expanded
)

func (mode CommitScope) Capacity(count int, wanted func() map[string]bool) (int, map[string]bool) {
	if mode == Searchable && count > VisibleLimit {
		saved := wanted()
		return min(count, len(saved)), saved
	}
	return count, nil
}

func (r Recents) SavedCommits(common, worktree string, stars, recent []bookmark.Bookmark) map[string]bool {
	wanted := map[string]bool{}
	for _, bookmarks := range [][]bookmark.Bookmark{stars, recent} {
		for _, bookmark := range bookmarks {
			if bookmark.Kind == "commit" {
				wanted[bookmark.Target] = true
			}
		}
	}
	for _, visit := range r.rows {
		if visit.Kind == "commit" && visit.Common == common && visit.Worktree == worktree {
			wanted[visit.Target] = true
		}
	}

	return wanted
}
