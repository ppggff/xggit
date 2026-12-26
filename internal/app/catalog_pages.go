package app

import (
	"xggit/internal/cmdexec"
	"xggit/internal/connectionview"
	"xggit/internal/feature/catalog"
	"xggit/internal/repocatalog"
)

// catalogHost serves the catalog and the window that manages it.
type catalogHost struct{ featureHost }

func (a *App) catalogHost() catalog.Host { return catalogHost{featureHost{a}} }

func (h catalogHost) Catalog() *catalog.Engine { return &h.a.catalog }
func (h catalogHost) Opening() bool            { return h.a.openJob.Busy || len(h.a.openQueue) > 0 }
func (h catalogHost) Covered() bool            { return h.a.navigator.Open() || h.a.otherWorkspacePanelOpen() }
func (h catalogHost) Front() bool              { return h.a.managementSection == "catalog" }
func (h catalogHost) ShowFront()               { h.a.managementSection = "catalog" }

func (h catalogHost) Reading() (string, connectionview.Reading, bool) {
	return h.a.connectionUI.CatalogReading()
}

func (h catalogHost) Rename(renames []catalog.Rename) {
	w := h.a.resume
	if w == nil {
		return
	}
	for _, rename := range renames {
		renameInputs(rename, w.inputs)
		renameInputs(rename, w.restoreInputs)
		w.focus, w.restoreFocus = rename.Apply(w.focus), rename.Apply(w.restoreFocus)
	}
}

func renameInputs(rename catalog.Rename, positions map[string]inputPosition) {
	for key, position := range positions {
		if next := rename.Apply(key); next != key {
			positions[next] = position
			delete(positions, key)
		}
	}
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
		if e := a.commands.executions[request]; e != nil && e.Kernel.Result.Status == "failed" && e.Kernel.Result.Error != nil {
			return e.Kernel.Result.Error.Message
		}
		return ""
	})
}

// catalogFailure tells why the catalog could not be read or saved, unless the
// application already shows another problem.
func (a *App) catalogFailure(err error) {
	if old, notice := a.catalog.Failed(err); a.error == "" || a.error == old {
		a.error = notice
	}
}

func (a *App) catalogRecovered() {
	if old := a.catalog.Recovered(); a.error == old {
		a.error = ""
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
