package workspace

import (
	"xggit/internal/feature"
)

// CommandScope says which navigation and inverse operations belong to
// an admitted command. A selection can open another page even if its
// parameters initially named the page on screen.
type CommandScope struct{ Page, Repository, Standalone bool }
type CommandContext struct {
	Known, NeedsRepository, NeedsPage       bool
	State                                   feature.StateID
	Admission                               feature.Admission
	Locate, Selection, Lifecycle, Workspace bool
}

func (c CommandContext) Scope() CommandScope {
	if !c.Known {
		return CommandScope{}
	}
	local := c.NeedsPage && c.Admission != feature.AdmitForeground && (c.State == feature.StateHistory || c.State == feature.StateTabLayout) && !c.Locate && !c.Selection && !c.Lifecycle
	return CommandScope{Page: local, Repository: c.State == feature.StateRepositoryPreferences || local,
		Standalone: !c.NeedsRepository && !c.Workspace && !c.Lifecycle && !c.Selection}
}

// Steering compares opaque live identities only. The window performs any
// cancellation after comparing the initiating execution with the active one.
type Steering[S comparable] struct {
	Scope                                       CommandScope
	Owner, ReadOwner, WorkspaceOwner            S
	Workspace, Activates, LocalRead, Background bool
}

func (v Steering[S]) Replaces(kind string, active S) (S, bool) {
	if !v.Background && !v.Workspace {
		switch kind {
		case "retry-query", "select-commit", "compare-commits", "select-file", "filter", "scope", "search", "replay-search", "search-navigation", "undo", "redo", "locate", "refresh", "switch-page", "close-page", "switch-repository", "switch-worktree", "navigate-history", "open-file", "open-working", "open-stash", "new-search-tab", "new-revision-tab":
			return v.Owner, true
		case "open-repository":
			return active, true
		}
	}
	var zero S
	return zero, false
}
func (v Steering[S]) AffectsUndo(candidate, active S) bool {
	if v.Scope.Standalone || v.Scope.Repository && candidate != v.Owner || v.LocalRead && candidate != v.ReadOwner {
		return false
	}
	return !v.Workspace || candidate == v.WorkspaceOwner || v.Activates && candidate == active
}
