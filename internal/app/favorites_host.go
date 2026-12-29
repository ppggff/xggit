package app

// Cross-feature coordination. Connect bookmark edits to the repository listing, saved
// preferences and undo record.

import (
	"fmt"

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
	items, now := h.a.sidebarSource(h.owner).Bookmarks(sidebar.Favorites), h.owner.current().sidebar
	return favorites.Listing{
		Items: items, Visible: sidebarSource(h.owner).VisibleStars(items),
		Before: sidebar.PreferencesFact.Of(sidebar.Describe(now, sidebar.Favorites)),
		After:  sidebar.PreferencesFact.Of(sidebar.Describe(now.ArrangedFavorites(), sidebar.Favorites)),
	}
}

func (h favoritesHost) Save(e *cmdexec.Execution, c favorites.Change) (func(), error) {
	s := h.owner
	stored := h.a.prefs
	stored.Stars = favorites.Replacement(h.a.prefs.Stars, s.repo.Identity(), c.List)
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
	err = favorites.Stage(a.sessions.IndexOf(s), len(pair.after.Sessions), undo != nil, arranged,
		func(i int) { s.capturePendingUndo(&pair.after.Sessions[i], *undo) },
		func(i int) {
			next := &pair.after.Sessions[i]
			next.GroupSort = sidebar.OrderedFavorites(next.GroupSort)
		})
	if err != nil {
		return err
	}
	markPairedSequenceEffect(&pair.after, request)
	return a.writePairedPreferenceSnapshot(pair)
}
