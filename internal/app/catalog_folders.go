package app

// Cross-feature coordination. Bind a folder chosen in the browser to the still-current
// catalog draft.

import (
	"xggit/internal/connectionform"
	"xggit/internal/feature/browse"
	"xggit/internal/feature/catalog"
	"xggit/internal/repocatalog"
)

// catalogFolders lets the user choose the folder of the repository that is
// being edited. It is written like an edit by hand.
type catalogFolders struct{ a *App }

func (v catalogFolders) Connections() map[string]repocatalog.ConnectionProfile {
	return v.a.catalog.Snapshot().Connections
}

func (v catalogFolders) Draft() (browse.Draft, bool) {
	a, shown := v.a, v.a.catalog.State.Shown()
	if !shown.ShowsRepositories() || catalog.Unavailable(a.catalogHost()) != "" {
		return browse.Draft{}, false
	}
	key, _ := a.catalog.Draft(shown.Selected)
	return browse.Draft{Key: key, Window: a.catalogToken(), Token: a.catalog.DraftToken(a.commandRun(), key)}, true
}

func (v catalogFolders) Resolve(repository string) string {
	key, _ := v.a.catalog.Draft(repository)
	return key
}

func (v catalogFolders) Location(draft browse.Draft) browse.Location {
	_, d := v.a.catalog.Draft(draft.Key)
	return browse.Location{Remote: d.Kind == "ssh-git", Connection: d.Connection,
		Address: connectionform.Address{Host: d.Host, User: d.User, Port: d.Port, Path: d.Path, Git: d.Git, Python: d.Python, Adapter: d.Adapter}}
}

func (v catalogFolders) Fill(draft browse.Draft, choice browse.Choice) (browse.Filling, error) {
	_, before := v.a.catalog.Draft(draft.Key)
	fields := before.FolderFields(choice.Path, choice.Connection, choice.Server)
	h := v.a.catalogHost()
	edit, err := catalog.Fill(h, draft.Key, draft.Token, fields)
	if err != nil {
		return browse.Filling{}, err
	}
	return browse.Filling{Target: edit.Target(), Effects: edit.Effects(), Install: func() { edit.Install(h) }}, nil
}
