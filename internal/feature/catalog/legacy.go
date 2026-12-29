package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"os"
	"path/filepath"
	"sort"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// Read-only copies are collected before any legacy settings/checkpoint writes.
// They are not logged or exposed by UI state.
func LegacyFiles(settings, workspace string, limit int) (map[string][]byte, error) {
	files := map[string][]byte{}
	for name, source := range map[string]string{"settings.json": settings, "session.json": filepath.Join(workspace, "session.json")} {
		f, err := os.Open(source)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
		f.Close()
		if err != nil {
			return nil, err
		}
		if len(data) > limit || !json.Valid(data) {
			return nil, fmt.Errorf("legacy %s is invalid or too large; migration stopped", name)
		}
		files[name] = data
	}
	return files, nil
}

// LegacyInput only reads compatibility fields. It is consumed synchronously
// before updating the store. In particular, an identity key from a bookmark
// or a search does not prove the existence of a worktree at that path.
type LegacyInput struct {
	GitExecutable string
	Profiles      map[string]gitread.SSHConfig
	Locations     []string
	Identities    []iter.Seq[string]
	Open          iter.Seq[*gitread.Repo]
}

func (v LegacyInput) Snapshot(observed *gitread.Repo, requested ...string) (repocatalog.LegacySnapshot, error) {
	git, err := gitread.NormalizeExecutable(v.GitExecutable)
	if err != nil {
		return repocatalog.LegacySnapshot{}, err
	}
	input := repocatalog.LegacySnapshot{GitExecutable: git}
	connections := map[string]gitread.SSHConfig{}
	for id, cfg := range v.Profiles {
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
	for _, location := range v.Locations {
		if err := add(location, "", false); err != nil {
			return input, err
		}
	}
	identities := map[string]bool{}
	for _, keys := range v.Identities {
		for key := range keys {
			identities[key] = true
		}
	}
	for key := range identities {
		if err := add(key, key, false); err != nil {
			return input, err
		}
	}
	for repo := range v.Open {
		if err := add(repo.Location(), repo.Identity(), repo.Common != ""); err != nil {
			return input, err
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

// Import preserves previous recency after the one-time migration. Backup
// bytes and the catalog edit stay inside one optimistic store update.
func Import(store *repocatalog.Store, input repocatalog.LegacySnapshot, backups map[string][]byte, recent []string) error {
	return store.Update(store.Revision(), backups, func(next *repocatalog.Catalog) error {
		if err := next.ImportLegacy(input); err != nil {
			return err
		}
		if !next.Managed {
			for i, location := range recent {
				if ref, ok := next.Resolve(location); ok {
					e := next.Entries[ref.EntryID]
					if e.LastOpened == 0 {
						e.LastOpened = int64(len(recent) - i)
						next.Entries[e.ID] = e
					}
				}
			}
			next.Managed = true
		}
		return nil
	})
}
