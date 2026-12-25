package app

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/browse"
	"xggit/internal/feature/connections"
	"xggit/internal/gitread"
)

// browseHost serves the window that shows folders.
type browseHost struct{ featureHost }

func (a *App) browseHost() browse.Host { return browseHost{featureHost{a}} }

func (h browseHost) Browser() *browse.Engine   { return &h.a.browse }
func (h browseHost) Slot() *cmdexec.Slot       { return &h.a.chooseJob }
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
	return func() { s.a.prefs.RepositoryBrowserHistory = visits }, nil
}

func browsedOpening(id string, args cmdexec.Args) browse.Opening {
	return browse.Opening{Command: id, Path: args.Path, Token: args.ProjectionToken, Host: args.Host, User: args.User, Port: args.Port, Git: args.Git, Python: args.Python, Adapter: args.Adapter}
}

// closeBrowser closes the window that a repository is opened from, if it is.
func (a *App) closeBrowser(e *cmdexec.Execution, id string, args cmdexec.Args) error {
	if args.ProjectionToken == "" {
		return nil
	}
	return a.browse.HandOver(a.browseHost(), e, browsedOpening(id, args))
}
