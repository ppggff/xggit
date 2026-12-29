package app

import (
	"testing"
	"xggit/internal/operation"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/catalog"
	"xggit/internal/repocatalog"
)

// shownCatalog is what the management window holds, in its saved form.
func shownCatalog(a *App) catalog.SavedWindow { return a.catalog.State.Save().Catalog }

// setCatalog installs other content without a command.
func setCatalog(a *App, edit func(*catalog.SavedWindow)) {
	v := a.catalog.State.Save()
	edit(&v.Catalog)
	a.catalog.Restore(a.catalogHost(), v)
}

func setCatalogOpen(a *App, open bool) {
	setCatalog(a, func(v *catalog.SavedWindow) { v.Open = open })
}

func setPathInput(a *App, path string) { a.catalog.State = a.catalog.State.WithPath(path) }

func useCatalog(a *App, store *repocatalog.Store) { a.catalog.Use(store, a.catalog.Legacy()) }

// catalogWork puts a task into the slot, which the window has started or not.
func catalogWork(a *App, slot cmdexec.Slot, fromWindow bool) {
	*a.catalog.Slot() = slot
	a.catalog.Verifying(fromWindow)
}

func catalogEntries(a *App) []repocatalog.Entry {
	w := a.catalog.State.Shown()
	return catalog.Entries(a.catalog.Snapshot(), w.Query, w.Mode)
}

// openCatalogWindow opens the window without a command in the history, so that
// the usage of the toolbar stays as it is.
func openCatalogWindow(t *testing.T, a *App) {
	t.Helper()
	d, _ := findCommand(catalog.OpenCommand)
	route, ok := formalCommandRoutes[d.handler]
	if !ok {
		t.Fatal("the window has no command")
	}
	req := a.pageExportRequest(catalog.OpenCommand, cmdexec.Empty{})
	prepared, err := route.prepare(a, req, commandInput{})
	if err != nil {
		t.Fatal(err)
	}
	e, err := prepared.start(cmdexec.Result{Version: UICommandSchema, RequestID: operation.Token(), CommandID: catalog.OpenCommand})
	if err != nil {
		t.Fatal(err)
	}
	prior := a.commands.active
	a.commands.active = e
	defer func() { a.commands.active = prior }()
	if err = prepared.apply(a, e); err != nil {
		t.Fatal(err)
	}
	e.Kernel.FinishBody(nil)
}

func restoreCatalog(a *App, w catalog.SavedWindow) {
	setCatalog(a, func(v *catalog.SavedWindow) { *v = w })
}

func draftOf(a *App, key string) catalog.Draft {
	_, d := a.catalog.Draft(key)
	return d
}

func catalogOf(store *repocatalog.Store) (c catalog.Engine) {
	c.Use(store, nil)
	return c
}

// restoredBaseline is what a baseline from an older file becomes.
func restoredBaseline(a *App, old string) string {
	setCatalog(a, func(v *catalog.SavedWindow) { v.Drafts = map[string]*catalog.Draft{"old": {Baseline: old}} })
	return shownCatalog(a).Drafts["old"].Baseline
}

// waitingRequest is the command whose failure the window will show.
func waitingRequest(a *App) (id string) {
	a.catalog.State.Problem(func(request string) string { id = request; return "" })
	return id
}
