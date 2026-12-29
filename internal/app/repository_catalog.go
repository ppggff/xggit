package app

// Cross-feature coordination. Load and synchronize the repository catalog with legacy
// preferences and backup snapshots.

import (
	"iter"
	"maps"
	"path/filepath"

	"xggit/internal/feature/catalog"
	"xggit/internal/feature/connections"
	"xggit/internal/feature/workspace"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sessionstate"
)

func (a *App) loadCatalog() {
	// Do not migrate a second process's workspace or a schema we could not load.
	if a.resume == nil || a.resume.blocked || prefPath() == "" {
		a.catalog.MarkBroken("会话状态不可用，仓库目录迁移未执行")
		return
	}
	backups, err := catalog.LegacyFiles(prefPath(), workspace.Directory(prefPath()), sessionstate.MaxBytes)
	if err != nil {
		a.catalogFailure(err)
		return
	}
	store, err := repocatalog.Open(filepath.Dir(prefPath()))
	if err != nil {
		a.catalogFailure(err)
		return
	}
	a.catalog.Use(store, backups)
	a.syncCatalogWithBackup(nil, backups)
	if a.catalog.Broken() == "" {
		a.catalogPrepareRestore()
	}
}

func (a *App) syncCatalog(observed *gitread.Repo, requested ...string) {
	if a.catalog.Store() != nil {
		a.syncCatalogWithBackup(observed, nil, requested...)
	}
}
func (a *App) syncCatalogWithBackup(observed *gitread.Repo, backups map[string][]byte, requested ...string) {
	if backups == nil {
		backups = a.catalog.Legacy()
	}
	input, err := a.catalogLegacySnapshot(observed, requested...)
	if err == nil {
		err = catalog.Import(a.catalog.Store(), input, backups, a.prefs.RecentRepos)
	}
	if err != nil {
		a.catalogFailure(err)
	} else {
		a.catalogRecovered()
		a.catalog.Migrated()
		a.syncCatalogNames()
	}
}

// The compatibility adapter is the only catalog code aware of old prefs/UI
// types. It does not alter them or interpret a pathname using the local FS.
func (a *App) catalogLegacySnapshot(observed *gitread.Repo, requested ...string) (repocatalog.LegacySnapshot, error) {
	locations := append([]string{a.prefs.ActiveRepo}, a.prefs.RecentRepos...)
	for _, s := range a.prefs.OpenSessions {
		locations = append(locations, s.Path)
		for _, p := range s.Pages {
			locations = append(locations, p.Path)
		}
		for _, p := range s.WorkPages {
			locations = append(locations, p.Path)
		}
	}
	visits := func(yield func(string) bool) {
		for _, visit := range a.prefs.NavigatorRecent.All() {
			if !yield(visit.Common) {
				return
			}
		}
	}
	legacy := catalog.LegacyInput{
		GitExecutable: a.prefs.GitExecutable, Profiles: a.prefs.SSHProfiles, Locations: locations,
		Identities: []iter.Seq[string]{maps.Keys(a.prefs.Stars), maps.Keys(a.prefs.Recent), maps.Keys(a.prefs.Searches), visits},
		Open: func(yield func(*gitread.Repo) bool) {
			for _, s := range a.sessions.All() {
				if s.repo != nil && !s.unavailable.Present() && !yield(s.repo) {
					return
				}
			}
		},
	}
	return legacy.Snapshot(observed, requested...)
}

// M1 adds queryable identities, not a new management interaction. Existing
// command IDs and path-based reading restoration keep their current semantics.
type UICatalogState struct {
	InteractionError string               `json:"interactionError,omitempty"`
	Token            string               `json:"token"`
	Check            *connections.Check   `json:"check,omitempty"`
	Panel            catalog.SavedWindow  `json:"panel"`
	SavedSources     []string             `json:"savedSources"`
	Available        bool                 `json:"available"`
	Data             *repocatalog.Catalog `json:"data,omitempty"`
	Error            string               `json:"error,omitempty"`
}

func (a *App) catalogUIState() UICatalogState {
	v := UICatalogState{InteractionError: a.catalogProblem(), Token: a.catalogToken(), Available: a.catalog.Available(), Error: a.catalog.Broken(), Panel: a.catalog.Saved(a.catalogHost()).Catalog, SavedSources: a.sourceReadings.Keys(), Check: a.connections.State.Check()}
	if a.catalog.Store() != nil {
		c := a.catalog.Store().Snapshot()
		v.Data = &c
	}
	return v
}
