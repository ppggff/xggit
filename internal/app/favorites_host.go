package app

// Cross-feature coordination. Connect bookmark edits to the repository listing, saved
// preferences and undo record.

import (
	"fmt"
	"maps"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/sidebar"
	"xggit/internal/operation"
	"xggit/internal/refname"
)

type favoritesHost struct{ repositoryHost }

func (t availabilityContext) favoritesHost() favorites.Host {
	return favoritesHost{t.repositoryHost()}
}

func (h favoritesHost) Favorites() []bookmark.Bookmark {
	return h.a.prefs.Stars[h.owner.repo.Identity()]
}
func (h favoritesHost) Label(target string) string { return refname.Label(target) }
func (h favoritesHost) Settle() error              { return h.a.checkpoint(true) }

func (h favoritesHost) Listed() favorites.Listing {
	items, now := h.a.sortedBookmarks(h.owner, sidebar.Favorites), h.owner.current().sidebar
	return favorites.Listing{
		Items: items, Visible: visibleStarIndices(h.owner, items),
		Before: sidebar.PreferencesFact.Of(sidebar.Describe(now, sidebar.Favorites)),
		After:  sidebar.PreferencesFact.Of(sidebar.Describe(arrangedFavorites(now), sidebar.Favorites)),
	}
}

func (h favoritesHost) Save(e *cmdexec.Execution, c favorites.Change) (func(), error) {
	s := h.owner
	stored := h.a.prefs
	stored.Stars = maps.Clone(h.a.prefs.Stars)
	if stored.Stars == nil {
		stored.Stars = map[string][]bookmark.Bookmark{}
	}
	stored.Stars[s.repo.Identity()] = c.List
	var undo *undoCommand
	if c.Undo != nil {
		if undoProjectionOf(e) == nil {
			return nil, fmt.Errorf("缺少原收藏撤销发布合同")
		}
		undo = &undoCommand{Stored: savedUndo{ID: operation.Token(), Kind: "favorite", Bookmark: c.Undo.Bookmark, WasStarred: c.Undo.Present, StarIndex: c.Undo.Index}}
	}
	if err := h.a.saveFavorites(e.Result, s, stored, undo, c.Arranged); err != nil {
		return nil, err
	}
	return func() {
		h.a.installFavoriteLists(stored.Stars)
		if c.Arranged {
			s.current().installFavoriteOrder()
		}
		if undo != nil {
			stageUndo(e, s, *undo)
		}
	}, nil
}

// saveFavorites writes the settings and the session of the repository as a
// pair. The inverse has the identity that it is published with, but no receipt
// yet, so recovery does not claim to have seen one.
func (a *App) saveFavorites(request cmdexec.Result, s *session, stored prefs, undo *undoCommand, arranged bool) error {
	pair, err := a.preparePairedPreferenceSnapshot(stored)
	if err != nil {
		return err
	}
	index := a.sessions.IndexOf(s)
	if index < 0 || index >= len(pair.after.Sessions) {
		return fmt.Errorf("原收藏仓库未包含在快照")
	}
	next := &pair.after.Sessions[index]
	if undo != nil {
		s.capturePendingUndo(next, *undo)
	}
	if arranged {
		if next.GroupSort == nil {
			next.GroupSort = map[string]sidebar.Order{}
		}
		next.GroupSort[sidebar.Favorites] = sidebar.Order{Order: sidebar.Custom}
	}
	markPairedSequenceEffect(&pair.after, request)
	return a.writePairedPreferenceSnapshot(pair)
}
