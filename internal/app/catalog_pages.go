package app

// Cross-feature coordination. Connect catalog commands to the active workspace, its panels
// and their failure reports.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/connectionview"
	"xggit/internal/feature/catalog"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/workspacenav"
)

// catalogHost serves the catalog and the window that manages it.
type catalogHost struct{ featureHost }

func (a *App) catalogHost() catalog.Host { return catalogHost{featureHost{a}} }

func (h catalogHost) Catalog() *catalog.Engine { return &h.a.catalog }
func (h catalogHost) Opening() bool            { return h.a.openJob.Busy || len(h.a.openQueue) > 0 }
func (h catalogHost) Covered() bool            { return h.a.navigator.Open() || h.a.otherWorkspacePanelOpen() }
func (h catalogHost) Front() bool              { return h.a.management.Section() == "catalog" }
func (h catalogHost) ShowFront()               { h.a.showCatalogSection() }

func (h catalogHost) Reading() (string, connectionview.Reading, bool) {
	return h.a.connectionUI.CatalogReading()
}

func (h catalogHost) Rename(renames []catalog.Rename) {
	w := h.a.resume
	if w == nil {
		return
	}
	w.renameInputKeys(renames)
}

func (h catalogHost) CloseOthers(e *cmdexec.Execution) {
	h.a.coordinatePanelClose(e, "commands")
	h.a.coordinatePanelClose(e, "ssh")
	h.a.coordinatePanelClose(e, "navigator")
}

func (a *App) catalogToken() string { return a.catalog.Token(a.commandRun()) }

// catalogProblem is why the last command of the window failed, or "".
func (a *App) catalogProblem() string {
	return a.catalog.State.Problem(func(request string) string {
		if e := a.commands.Execution(request); e != nil && e.Kernel.Result.Status == "failed" && e.Kernel.Result.Error != nil {
			return e.Kernel.Result.Error.Message
		}
		return ""
	})
}

// catalogFailure tells why the catalog could not be read or saved, unless the
// application already shows another problem.
func (a *App) catalogFailure(err error) {
	if old, notice := a.catalog.Failed(err); a.error == "" || a.error == old {
		a.reportError(notice)
	}
}

func (a *App) catalogRecovered() {
	if old := a.catalog.Recovered(); a.error == old {
		a.reportError("")
	}
}

// openSources are the sources of the open repositories.
func (a *App) openSources() []repocatalog.Reference {
	var out []repocatalog.Reference
	for _, s := range a.sessions.All() {
		if ref, ok := a.catalogRefForSession(s); ok {
			out = append(out, ref)
		}
	}
	return out
}

func (a *App) setCatalogPath(value string) {
	a.catalog.State = a.catalog.State.WithPath(value)
}

func repoName(s *session) string {
	return catalog.DisplayName(s.repo, s.displayName, s.unavailable.Present())
}

func repositoryLabels(sessions workspacenav.Tabs[*session]) map[*session]string {
	return catalog.Labels(sessions.All(), sessions.Len(), func(s *session) (*gitread.Repo, string, bool) {
		if s == nil {
			return nil, "", false
		}
		return s.repo, s.displayName, s.unavailable.Present()
	})
}
