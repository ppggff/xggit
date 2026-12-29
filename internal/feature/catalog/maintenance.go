package catalog

import (
	"fmt"
	"time"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// Update takes the same optimistic revision as the original snapshot without
// copying unrelated entries and credentials for a revision-only check.
func Update(store *repocatalog.Store, edit func(*repocatalog.Catalog) error) error {
	if store == nil {
		return fmt.Errorf("仓库目录不可用")
	}
	return store.Update(store.Revision(), nil, edit)
}
func Touch(location string, now func() time.Time) func(*repocatalog.Catalog) error {
	return func(c *repocatalog.Catalog) error {
		if ref, ok := c.Resolve(location); ok {
			e := c.Entries[ref.EntryID]
			e.LastOpened = now().UnixMilli()
			c.Entries[e.ID] = e
		}
		return nil
	}
}
func RecordSSH(r *gitread.Repo) func(*repocatalog.Catalog) error {
	return func(c *repocatalog.Catalog) error {
		ref, e, _, err := c.Lookup(r.Identity())
		if err != nil {
			return err
		}
		profile := repocatalog.ExecutionProfile{Name: "SSH Git", Backend: repocatalog.SSHGit, Adapter: r.Endpoint.EffectiveAdapter(), Git: r.Endpoint.Git, Python: r.Endpoint.Python}
		profile.ID = c.InternExecution(profile)
		var name *string
		if !e.Managed {
			value := DiscoveredName(r)
			name = &value
		}
		_, err = c.Manage(ref.SourceID, name, nil, nil, profile.ID, nil)
		return err

	}
}
