package app

import (
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature/browse"
	"xggit/internal/repocatalog"
)

// catalogFolders lets the user choose the folder of the repository that is
// being edited. It is written like an edit by hand.
type catalogFolders struct{ a *App }

func (v catalogFolders) Connections() map[string]repocatalog.ConnectionProfile {
	if v.a.catalog.store == nil {
		return nil
	}
	return v.a.catalog.store.Snapshot().Connections
}

func (v catalogFolders) Draft() (browse.Draft, bool) {
	a, panel := v.a, v.a.catalog.panel
	if !panel.Open || panel.Section != "" && panel.Section != "repositories" || a.catalogPanelDisabled("catalog.select") != "" {
		return browse.Draft{}, false
	}
	key, _ := a.catalogDraftValue(panel.Selected)
	return browse.Draft{Key: key, Window: a.catalogPanelToken(), Token: a.draftFormState("catalog", key).Token}, true
}

func (v catalogFolders) Resolve(repository string) string {
	key, _ := v.a.catalogDraftValue(repository)
	return key
}

func (v catalogFolders) Location(draft browse.Draft) browse.Location {
	_, d := v.a.catalogDraftValue(draft.Key)
	return browse.Location{Remote: d.Kind == "ssh-git", Connection: d.Connection,
		Address: connectionform.Address{Host: d.Host, User: d.User, Port: d.Port, Path: d.Path, Git: d.Git, Python: d.Python, Adapter: d.Adapter}}
}

func (v catalogFolders) Fill(draft browse.Draft, choice browse.Choice) (browse.Filling, error) {
	args := cmdexec.Args{Repository: draft.Key, ProjectionToken: draft.Token, Path: choice.Path, Kind: "local-git",
		Present: map[string]bool{"kind": true, "path": true, "host": true, "user": true, "port": true, "connection": true}}
	server := choice.Server
	if server.Host != "" {
		args.Kind, args.Host, args.User, args.Connection = "ssh-git", server.Host, server.User, choice.Connection
		if server.Port != 0 {
			args.Port = strconv.Itoa(server.Port)
		}
	}
	if _, before := v.a.catalogDraftValue(draft.Key); args.Kind != before.Kind {
		args.Present["git"], args.Present["python"] = true, true
		args.Git, args.Python = server.Git, server.Python
	}
	edit, err := v.a.resolveCatalogDraft(args)
	if err != nil {
		return browse.Filling{}, err
	}
	filling := browse.Filling{Target: edit.after, Install: edit.swap}
	if edit.changed {
		filling.Effects = []cmdkernel.Effect{{Kind: edit.kind, Before: edit.before, After: edit.after}}
	}
	return filling, nil
}
