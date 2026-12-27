package app

// Registration. Bind the inverse implementations declared by each feature to the undo
// catalog.

import (
	"fmt"
	"xggit/internal/feature"
	"xggit/internal/feature/favorites"
	"xggit/internal/feature/history"
	"xggit/internal/feature/undo"
	"xggit/internal/feature/workspace"
)

type inverseCatalog = undo.Registry[inverseAction]

var inverseRegistry inverseCatalog

// Bind each feature's rule to the services it needs. The registry contains
// no commands of its own and accepts no fallback for an unknown payload.
func bindInverse(item feature.Inverse) inverseAction {
	switch rule := item.(type) {
	case favorites.Inverse:
		return favoriteInverse{rule}
	case history.Inverse:
		return historyInverse{rule}
	case workspace.ClosedPage:
		return closedPageInverse{rule}
	default:
		panic(fmt.Sprintf("no coordinator for inverse %T", item))
	}
}

func makeInverseCatalog(actions []inverseAction, policies []feature.UndoPolicy) inverseCatalog {
	registry, err := undo.Register(actions, policies)
	if err != nil {
		panic(err)
	}
	return registry
}
