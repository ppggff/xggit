package app

// Cross-feature coordination. Join the chooser to catalog entries, connection preferences and
// repository opening.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/browse"
	"xggit/internal/feature/connections"
	"xggit/internal/gitread"
)

// browseHost serves the window that shows folders.
type browseHost struct{ featureHost }

func (a *App) browseHost() browse.Host { return browseHost{featureHost{a}} }

func (h browseHost) Browser() *browse.Engine   { return &h.a.browse }
func (h browseHost) Slot() *cmdexec.Slot       { return h.a.chooserSlot() }
func (h browseHost) Exporting() bool           { return h.a.exports.Slot().Busy }
func (h browseHost) Settings() browse.Settings { return browseSettings{h.a} }
func (h browseHost) Catalog() browse.Catalog   { return catalogFolders{h.a} }
func (h browseHost) Bind(executor gitread.Executor) (*gitread.Binding, error) {
	return h.a.bindingForTask(executor)
}

type browseSettings struct{ a *App }

func (s browseSettings) Servers() []gitread.SSHConfig {
	return connections.Known(s.a.prefs.SSHProfiles)
}
func (s browseSettings) Visits() []browse.Visit { return s.a.prefs.RepositoryBrowserHistory }

func (s browseSettings) SaveVisits(visits []browse.Visit) (func(), error) {
	stored := s.a.prefs
	stored.RepositoryBrowserHistory = visits
	if err := s.a.persistPrefs(stored); err != nil {
		return nil, err
	}
	return func() { s.a.installBrowserVisits(visits) }, nil
}

func (h browseHost) Archived(path string) bool {
	ref, ok := h.a.catalogLookup(path)
	return ok && h.a.catalog.Store().Snapshot().Entries[ref.EntryID].Archived
}

func (h browseHost) Discover(d browse.Discovery) (feature.Intent[browse.Host], error) {
	a := h.a
	if a.win == nil && a.uiPost == nil {
		if d.Choice.Path != "" && a.closing {
			return nil, fmt.Errorf("应用正在关闭")
		}
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	id := d.Choice.Command
	v := &readLifecycleIntent{id: id, route: id, location: d.Choice.Path, application: true, startFocus: a.navigationFocus(),
		state: feature.LifecycleSummary{Operation: id, Phase: "requested", Location: d.Choice.Path}}
	return &linkedCommand[browse.Host, readLifecycleIntent]{value: v, start: a.beginReadLifecycle, apply: func(e *cmdexec.Execution) error {
		return a.applyRepositoryOpen(e, d)
	}}, nil
}

// closeBrowser hands over to the original execution, if it came from the browser.
func (a *App) closeBrowser(e *cmdexec.Execution, choice browse.Opening) error {
	if choice.Token == "" {
		return nil
	}
	return a.browse.HandOver(a.browseHost(), e, choice)
}

func (h browseHost) Repositories() browse.Repositories { return h }
func (h browseHost) Opening() bool                     { return h.a.openJob.Busy }
func (a *App) applyRepositoryOpen(e *cmdexec.Execution, d browse.Discovery) error {
	if d.Location == "" {
		a.choose(e)
		return nil
	}
	if err := a.closeBrowser(e, d.Choice); err != nil {
		return err
	}
	a.openConfigured(e, d.Location, d.Server)
	return nil
}
