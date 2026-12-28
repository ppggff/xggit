package catalog

import (
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

type SourceReport struct {
	Endpoint                                   gitread.SSHConfig
	Location, Head, Branch, ID, Name, Worktree string
	Active, Available                          bool
	Error                                      string
	LoadedRefs                                 int
}

// DescribeSource reads the installed Git snapshot, including for an unreachable
// host. Observing a workspace never reconnects or probes a source.
func DescribeSource(r *gitread.Repo, alias string, active, unavailable bool, reason string, loaded int) SourceReport {
	return SourceReport{
		Endpoint: r.Endpoint, Location: r.Location(), Head: r.Head, Branch: r.Branch,
		ID: r.Identity(), Name: DisplayName(r, alias, unavailable), Worktree: r.Path,
		Active: active, Available: !unavailable, Error: reason, LoadedRefs: loaded,
	}
}

// The catalog kind is independent of the provider's runtime capabilities.
func CatalogIdentity(c *repocatalog.Catalog, identity, location string) (entry, source, kind string) {
	if c == nil {
		return
	}
	ref, ok := c.Resolve(identity)
	if !ok {
		ref, ok = c.Resolve(location)
	}
	if ok {
		return ref.EntryID, ref.SourceID, string(c.Entries[ref.EntryID].Sources[ref.SourceID].Kind)
	}
	return
}
