package app

import (
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func (a *App) upsertCatalogRestore(saved savedSession) {
	for i, old := range a.restore {
		if saved.SourceID != "" && old.SourceID == saved.SourceID || saved.SourceID == "" && old.Path == saved.Path {
			a.restore[i] = saved
			return
		}
	}
	a.restore = append(a.restore, saved)
}
func (a *App) forgetClosedCatalogReading(location string) {
	if a.catalog.Store() == nil {
		return
	}
	c := a.catalog.Store().Snapshot()
	ref, ok := c.Resolve(location)
	if !ok {
		return
	}
	for key, saved := range a.sourceReadings {
		if other, ok := c.Resolve(saved.SourceID); ok && other == ref {
			delete(a.sourceReadings, key)
		}
	}
}
func (a *App) recordCatalogSSH(r *gitread.Repo) error {
	return a.catalogUpdate(func(c *repocatalog.Catalog) error {
		ref, e, _, err := c.Lookup(r.Identity())
		if err != nil {
			return err
		}
		profile := repocatalog.ExecutionProfile{Name: "SSH Git", Backend: repocatalog.SSHGit, Adapter: r.Endpoint.EffectiveAdapter(), Git: r.Endpoint.Git, Python: r.Endpoint.Python}
		profile.ID = c.InternExecution(profile)
		var name *string
		if !e.Managed {
			value := repoName(&session{repo: r})
			name = &value
		}
		_, err = c.Manage(ref.SourceID, name, nil, nil, profile.ID, nil)
		return err
	})
}

// Compatibility commands accept original Git identity and stable catalog IDs.
func (a *App) catalogSessionMatches(s *session, key string) bool {
	if s.repo.Identity() == key {
		return true
	}
	if a.catalog.Store() == nil {
		return false
	}
	c := a.catalog.Store().Snapshot()
	r, ok := c.Resolve(key)
	current, found := a.catalogRefForSession(s)
	return ok && found && r == current
}

func (a *App) catalogReadingMatches(saved savedSession, s *session) bool {
	if saved.Path != s.repo.Location() {
		return false
	}
	if saved.SourceID == "" || a.catalog.Store() == nil {
		return true
	}
	c := a.catalog.Store().Snapshot()
	wanted, ok := c.Resolve(saved.SourceID)
	actual, found := c.Resolve(s.repo.Identity())
	return ok && found && wanted == actual
}
