package app

// Cross-feature coordination. Adapt stable catalog identities and startup order.

import (
	"xggit/internal/feature/workspace"
)

type startupState = workspace.State[savedSession]
type unavailableSession = workspace.Offline[savedSession]

func savedPlaceholder(v savedSession) unavailableSession { return workspace.Unavailable(v) }

func (v savedSession) Location() string { return v.Path }
func (v savedSession) Source() string   { return v.SourceID }

// Detach through the typed converters, without parsing JSON, replaying
// actions or normalizing legacy controls. The observer's temporary viewport
// flag belongs to live replacement only and has no field on disk.
func (v savedSession) Detached() savedSession {
	out := decodeAppSavedSession(encodeAppSavedSession(v))
	keepViewports := func(dst, src []savedPage) {
		for i := range src {
			dst[i].liveViewport = src[i].liveViewport
		}
	}
	keepClosed := func(dst, src []savedUndo) {
		for i, c := range src {
			if c.Closed != nil {
				dst[i].Closed.liveViewport = c.Closed.liveViewport
			}
		}
	}
	keepViewports(out.Pages, v.Pages)
	keepViewports(out.WorkPages, v.WorkPages)
	keepViewports(out.Trail.Visits, v.Trail.Visits)
	keepClosed(out.Undo, v.Undo)
	keepClosed(out.Redo, v.Redo)
	return out
}

func (a *App) queueWorkspaceStartup(paths []string) {
	a.resetStartupNavigation()
	a.openQueue = append([]string(nil), paths...)
	if len(paths) == 0 {
		a.startup = workspace.Start(a.prefs.OpenSessions, a.prefs.ActiveRepo)
		a.openQueue = a.startup.Paths()
	}
}
func (a *App) finishStartupPaths(paths ...string)  { a.startup = a.startup.Done(paths...) }
func (a *App) forgetStartupFocus()                 { a.startup = a.startup.WithActive("") }
func (a *App) upsertCatalogRestore(v savedSession) { a.startup = a.startup.Remember(v) }

func (a *App) resetStartupNavigation() { a.startup = a.startup.ResetNavigation() }
func (a *App) steerStartup()           { a.startup = a.startup.Steered() }

func (a *App) discardPendingOpens() { a.openQueue = nil }
