package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sessionstate"
)

type catalogRuntime struct {
	readingVersion uint64
	readingScene   string
	panelEpoch     uint64
	inputSession   uint64
	panel          catalogPanelState
	job            cmdexec.Slot
	readings       map[string]savedSession
	check          *profileCheck
	fromPanel      bool
	store          *repocatalog.Store
	err            string
	backup         map[string][]byte
	message        string
}

func (a *App) loadCatalog() {
	// Do not migrate a second process's workspace or a schema we could not load.
	if a.resume == nil || a.resume.blocked || prefPath() == "" {
		a.catalog.err = "会话状态不可用，仓库目录迁移未执行"
		return
	}
	backups, err := catalogLegacyFiles()
	if err != nil {
		a.catalogFailure(err)
		return
	}
	store, err := repocatalog.Open(filepath.Dir(prefPath()))
	if err != nil {
		a.catalogFailure(err)
		return
	}
	a.catalog.store = store
	a.catalog.backup = backups
	a.syncCatalogWithBackup(nil, backups)
	if a.catalog.err == "" {
		a.catalogPrepareRestore()
	}
}

// Read-only copies are collected before any legacy settings/checkpoint writes.
// They are not logged or exposed by UI state.
func catalogLegacyFiles() (map[string][]byte, error) {
	files := map[string][]byte{}
	for name, source := range map[string]string{"settings.json": prefPath(), "session.json": filepath.Join(workspacePath(), "session.json")} {
		f, err := os.Open(source)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(f, sessionstate.MaxBytes+1))
		f.Close()
		if err != nil {
			return nil, err
		}
		if len(data) > sessionstate.MaxBytes || !json.Valid(data) {
			return nil, fmt.Errorf("legacy %s is invalid or too large; migration stopped", name)
		}
		files[name] = data
	}
	return files, nil
}

func (a *App) catalogFailure(err error) {
	a.catalog.err = err.Error()
	message := "仓库目录未更新，原有浏览状态已保留：" + err.Error()
	if a.error == "" || a.error == a.catalog.message {
		a.error = message
	}
	a.catalog.message = message
}

func (a *App) syncCatalog(observed *gitread.Repo, requested ...string) {
	if a.catalog.store != nil {
		a.syncCatalogWithBackup(observed, nil, requested...)
	}
}
func (a *App) syncCatalogWithBackup(observed *gitread.Repo, backups map[string][]byte, requested ...string) {
	if backups == nil {
		backups = a.catalog.backup
	}
	input, err := a.catalogLegacySnapshot(observed, requested...)
	if err == nil {
		c := a.catalog.store.Snapshot()
		err = a.catalog.store.Update(c.Revision, backups, func(next *repocatalog.Catalog) error {
			if err := next.ImportLegacy(input); err != nil {
				return err
			}
			if !next.Managed {
				for i, location := range a.prefs.RecentRepos {
					if ref, ok := next.Resolve(location); ok {
						e := next.Entries[ref.EntryID]
						if e.LastOpened == 0 {
							e.LastOpened = int64(len(a.prefs.RecentRepos) - i)
							next.Entries[e.ID] = e
						}
					}
				}
				next.Managed = true
			}
			return nil
		})
	}
	if err != nil {
		a.catalogFailure(err)
	} else {
		if a.error == a.catalog.message {
			a.error = ""
		}
		a.catalog.message = ""
		a.catalog.err = ""
		a.catalog.backup = nil
		a.syncCatalogNames()
	}
}

// The compatibility adapter is the only catalog code aware of old prefs/UI
// types. It does not alter them or interpret a pathname using the local FS.
func (a *App) catalogLegacySnapshot(observed *gitread.Repo, requested ...string) (repocatalog.LegacySnapshot, error) {
	git, err := gitread.NormalizeExecutable(a.prefs.GitExecutable)
	if err != nil {
		return repocatalog.LegacySnapshot{}, err
	}
	input := repocatalog.LegacySnapshot{GitExecutable: git}
	connections := map[string]gitread.SSHConfig{}
	for id, cfg := range a.prefs.SSHProfiles {
		if err := cfg.Validate(); err != nil || cfg.ID() != id {
			return input, fmt.Errorf("invalid legacy SSH profile")
		}
		connections[id] = cfg
	}
	repos := map[string]repocatalog.LegacyRepository{}
	add := func(location, identity string, known bool) error {
		if location == "" {
			return nil
		}
		ep, target, err := gitread.ParseLocation(location)
		if err != nil {
			return fmt.Errorf("invalid legacy repository: %w", err)
		}
		repo := repos[location]
		if repo.Location == "" {
			repo.IdentityOnly = identity != "" && identity == location && !known
		}
		if known || identity == "" {
			repo.IdentityOnly = false
		}
		repo.Location, repo.Path = location, target
		if identity != "" {
			if repo.Identity != "" && repo.Identity != identity {
				return fmt.Errorf("conflicting legacy repository identity")
			}
			repo.Identity, repo.Observed = identity, repo.Observed || known
		}
		if ep.Host != "" {
			repo.Endpoint = ep.ID()
			if _, ok := connections[ep.ID()]; !ok {
				connections[ep.ID()] = ep
			}
		}
		repos[location] = repo
		return nil
	}
	locations := append([]string{a.prefs.ActiveRepo}, a.prefs.RecentRepos...)
	for _, saved := range a.prefs.OpenSessions {
		locations = append(locations, saved.Path)
		for _, page := range append(append([]savedPage(nil), saved.Pages...), saved.WorkPages...) {
			locations = append(locations, page.Path)
		}
	}
	for _, location := range locations {
		if err := add(location, "", false); err != nil {
			return input, err
		}
	}
	identities := map[string]bool{}
	for key := range a.prefs.Stars {
		identities[key] = true
	}
	for key := range a.prefs.Recent {
		identities[key] = true
	}
	for key := range a.prefs.Searches {
		identities[key] = true
	}
	for _, visit := range a.prefs.NavigatorRecent {
		identities[visit.Common] = true
	}
	for key := range identities {
		if err := add(key, key, false); err != nil {
			return input, err
		}
	}
	for _, s := range a.sessions.All() {
		if s.repo != nil && s.unavailable == nil {
			if err := add(s.repo.Location(), s.repo.Identity(), s.repo.Common != ""); err != nil {
				return input, err
			}
		}
	}
	if observed != nil {
		if err := add(observed.Location(), observed.Identity(), observed.Common != ""); err != nil {
			return input, err
		}
		if observed.Endpoint.Host != "" {
			connections[observed.Endpoint.ID()] = observed.Endpoint
		}
		// Git may resolve symlinks (/var -> /private/var on macOS). Preserve the
		// exact successfully opened locator as an alias without guessing on startup.
		for _, location := range requested {
			if err := add(location, observed.Identity(), observed.Common != ""); err != nil {
				return input, err
			}
			if location != "" {
				v := repos[location]
				v.Path = observed.Path
				repos[location] = v
			}
		}
	}
	keys := make([]string, 0, len(connections))
	for key := range connections {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		cfg := connections[key]
		input.Connections = append(input.Connections, repocatalog.LegacyConnection{Endpoint: key, Profile: repocatalog.ConnectionProfile{Name: cfg.Host, Host: cfg.Host, User: cfg.User, Port: cfg.Port}, Git: cfg.Git, Python: cfg.Python})
	}
	keys = keys[:0]
	for key := range repos {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		input.Repositories = append(input.Repositories, repos[key])
	}
	return input, nil
}

// M1 adds queryable identities, not a new management interaction. Existing
// command IDs and path-based reading restoration keep their current semantics.
type UICatalogState struct {
	InteractionError string               `json:"interactionError,omitempty"`
	Token            string               `json:"token"`
	Check            *profileCheck        `json:"check,omitempty"`
	Panel            catalogPanelState    `json:"panel"`
	SavedSources     []string             `json:"savedSources"`
	Available        bool                 `json:"available"`
	Data             *repocatalog.Catalog `json:"data,omitempty"`
	Error            string               `json:"error,omitempty"`
}

func (a *App) catalogUIState() UICatalogState {
	v := UICatalogState{InteractionError: a.catalogInteractionError(), Token: a.catalogPanelToken(), Available: a.catalog.store != nil && a.catalog.err == "", Error: a.catalog.err, Panel: a.catalogPanelSnapshot(), SavedSources: a.savedCatalogSources()}
	if a.catalog.check != nil {
		check := *a.catalog.check
		v.Check = &check
	}
	if a.catalog.store != nil {
		c := a.catalog.store.Snapshot()
		v.Data = &c
	}
	return v
}
