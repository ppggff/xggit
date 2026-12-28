package app

// Cross-feature coordination. Adapt stable catalog identities and startup order.

import (
	"xggit/internal/feature/workspace"
)

type startupState = workspace.State[savedSession]
type unavailableSession = workspace.Offline[savedSession]

func (v savedSession) Location() string { return v.Path }
func (v savedSession) Source() string   { return v.SourceID }

// Detach through the typed converters, without parsing JSON, replaying
// actions or normalizing legacy controls. The observer's temporary viewport
// flag belongs to live replacement only and has no field on disk.
func (v savedSession) Detached() savedSession {
	out := checkpoints.session.Detached(v)
	fields := func(s *savedSession) workspace.LivePages[savedPage, savedUndo] {
		return workspace.LivePages[savedPage, savedUndo]{Pages: s.Pages, WorkPages: s.WorkPages, Visits: s.Trail.Visits, Undo: s.Undo, Redo: s.Redo}
	}
	fields(&out).KeepViewports(fields(&v), func(c *savedUndo) *savedPage { return c.Closed }, func(p *savedPage) *bool { return &p.liveViewport })
	return out
}

func (a *App) queueWorkspaceStartup(paths []string) {
	a.startup, a.openQueue = a.startup.Queue(paths, a.prefs.OpenSessions, a.prefs.ActiveRepo)
}
func (a *App) finishStartupPaths(paths ...string) { a.startup = a.startup.Done(paths...) }

func (a *App) upsertCatalogRestore(v savedSession) { a.startup = a.startup.Remember(v) }

func (a *App) steerStartup() { a.startup = a.startup.Steered() }

func (a *App) discardPendingOpens() { a.openQueue = nil }
