package repocatalog

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
)

// LegacyRepository is already parsed by the compatibility adapter. No filesystem
// or network canonicalization takes place during import. Identity is supplied
// only for a previously recorded common identity or an actual Git observation.
type LegacyRepository struct {
	Location, Path, Endpoint, Identity string
	Observed                           bool
	IdentityOnly                       bool
}
type LegacyConnection struct {
	Endpoint string
	Profile  ConnectionProfile
	Git      string
	Python   string
}
type LegacySnapshot struct {
	GitExecutable string
	Connections   []LegacyConnection
	Repositories  []LegacyRepository
}

// ImportLegacy is idempotent, including imports after a crash before a workspace
// checkpoint. During M1 legacy preferences still own these compatibility
// profiles; the management phase will transfer ownership explicitly.
func (c *Catalog) ImportLegacy(input LegacySnapshot) error {
	if err := c.Validate(); err != nil {
		return err
	}
	next := c.Clone()
	next.Executions[LocalDefaultExecution] = ExecutionProfile{ID: LocalDefaultExecution, Name: "Local Git", Backend: LocalGit, Adapter: "local", Git: input.GitExecutable}
	for _, p := range input.Connections {
		id := stableID("connection", p.Endpoint)
		p.Profile.ID = id
		if _, exists := next.Connections[id]; !exists || !next.Managed {
			next.Connections[id] = p.Profile
		}
		eid := stableID("execution", p.Endpoint)
		if _, exists := next.Executions[eid]; !exists || !next.Managed {
			next.Executions[eid] = ExecutionProfile{ID: eid, Name: p.Profile.Name, Backend: SSHGit, Adapter: "ssh-helper", Git: p.Git, Python: p.Python}
		}
	}
	for _, repo := range input.Repositories {
		if err := next.observe(repo); err != nil {
			return err
		}
	}
	next.LegacyImported = true
	if err := next.Validate(); err != nil {
		return err
	}
	*c = next
	return nil
}

func (c *Catalog) observe(repo LegacyRepository) error {
	source := Source{Kind: LocalGit, Local: &LocalLocation{Path: repo.Path}, ExecutionID: LocalDefaultExecution}
	if repo.Endpoint != "" {
		connection, execution := LegacyConnectionIDs(repo.Endpoint)
		source = Source{Kind: SSHGit, SSH: &SSHLocation{ConnectionID: connection, Path: repo.Path}, ExecutionID: execution}
	}
	return c.recordSourceObservation(repo, source)
}

// The identity/alias calculation is shared data logic. It does not import an
// application preference snapshot or select an execution configuration.
func (c *Catalog) recordSourceObservation(repo LegacyRepository, initial Source) error {
	if repo.Location == "" || !validText(repo.Location) || !validPath(repo.Path, repo.Endpoint != "") {
		return fmt.Errorf("invalid legacy repository location")
	}
	byLocation, hasLocation := c.Resolve(repo.Location)
	byIdentity, hasIdentity := c.Resolve(repo.Identity)
	ref := byLocation
	if hasIdentity {
		ref = byIdentity
		if hasLocation && byLocation != byIdentity {
			keep, drop := byIdentity, byLocation
			if c.Entries[byLocation.EntryID].Managed && !c.Entries[byIdentity.EntryID].Managed {
				keep, drop = byLocation, byIdentity
			}
			ref = keep
			if err := c.mergeProvisional(keep, drop, repo.Identity); err != nil {
				return err
			}
		}
	}
	if !hasLocation && !hasIdentity {
		key := repo.Identity
		if key == "" {
			key = repo.Location
		}
		ref = Reference{stableID("entry", key), stableID("source", key)}
		name := filepath.Base(repo.Path)
		if repo.Endpoint != "" {
			name = path.Base(repo.Path)
		}
		s := cloneSource(initial)
		s.ID = ref.SourceID
		c.Entries[ref.EntryID] = Entry{ID: ref.EntryID, Name: name, DefaultSourceID: ref.SourceID, Sources: map[string]Source{ref.SourceID: s}}
	}
	e := c.Entries[ref.EntryID]
	s := e.Sources[ref.SourceID]
	if (repo.Endpoint == "") != (s.Kind == LocalGit) || s.Kind == SSHGit && c.Connections[s.SSH.ConnectionID].Endpoint() != repo.Endpoint {
		return fmt.Errorf("legacy source endpoint conflict")
	}
	if repo.Identity != "" {
		if s.CanonicalIdentity != "" && s.CanonicalIdentity != repo.Identity {
			return fmt.Errorf("repository target changed; explicit rebind required")
		}
		s.CanonicalIdentity = repo.Identity
		c.Aliases[repo.Identity] = ref
	}
	if repo.Observed && !s.TargetObserved {
		if repo.Identity == "" {
			return fmt.Errorf("observed repository requires canonical identity")
		}
		oldName := ""
		if s.Local != nil {
			oldName = filepath.Base(s.Local.Path)
			if !e.Managed && e.Name == oldName {
				e.Name = filepath.Base(repo.Path)
			}
			s.Local = &LocalLocation{repo.Path}
		} else {
			oldName = path.Base(s.SSH.Path)
			if !e.Managed && e.Name == oldName {
				e.Name = path.Base(repo.Path)
			}
			s.SSH = &SSHLocation{s.SSH.ConnectionID, repo.Path}
		}
		s.TargetObserved = true
	}
	if !repo.IdentityOnly && !slices.Contains(s.WorktreeLocations, repo.Location) {
		s.WorktreeLocations = append(s.WorktreeLocations, repo.Location)
		slices.Sort(s.WorktreeLocations)
	}
	e.Sources[s.ID] = s
	c.Entries[e.ID] = e
	c.Aliases[repo.Location] = ref
	return nil
}

// Merge only entries produced by the legacy bridge, after Git has supplied the
// shared common identity. Never merge independent user-managed entries by name,
// URL or OID. Old entry/source IDs remain aliases too.
func (c *Catalog) mergeProvisional(keep, drop Reference, identity string) error {
	if keep.EntryID == drop.EntryID {
		return fmt.Errorf("cannot merge two sources in one entry")
	}
	a, b := c.Entries[keep.EntryID], c.Entries[drop.EntryID]
	x, y := a.Sources[keep.SourceID], b.Sources[drop.SourceID]
	if b.Managed || len(b.Sources) != 1 || b.Group != "" || b.Favorite || b.Archived || x.Kind != y.Kind || y.CanonicalIdentity != "" && y.CanonicalIdentity != identity || x.Kind == SSHGit && c.Connections[x.SSH.ConnectionID].Endpoint() != c.Connections[y.SSH.ConnectionID].Endpoint() {
		return fmt.Errorf("cannot merge independently managed repository entries")
	}
	// Only generated entry names can be merged without discarding user metadata.
	defaultName := ""
	if y.Local != nil {
		defaultName = filepath.Base(y.Local.Path)
	} else {
		defaultName = path.Base(y.SSH.Path)
	}
	if b.Name != defaultName || b.Order != 0 {
		return fmt.Errorf("cannot merge renamed or reordered repository entry")
	}
	for _, location := range y.WorktreeLocations {
		if !slices.Contains(x.WorktreeLocations, location) {
			x.WorktreeLocations = append(x.WorktreeLocations, location)
		}
	}
	slices.Sort(x.WorktreeLocations)
	if !x.TargetObserved && y.TargetObserved {
		x.Local, x.SSH, x.TargetObserved = y.Local, y.SSH, true
	}
	a.Sources[x.ID] = x
	c.Entries[a.ID] = a
	for key, ref := range c.Aliases {
		if ref == drop {
			c.Aliases[key] = keep
		}
	}
	c.Aliases[drop.EntryID], c.Aliases[drop.SourceID] = keep, keep
	delete(c.Entries, drop.EntryID)
	return nil
}

// LegacyConnectionIDs is deliberately not a remote URL inference mechanism. Callers
// supply the exact legacy SSH endpoint identity, preserving OpenSSH alias rules.
func LegacyConnectionIDs(endpoint string) (connection, execution string) {
	return stableID("connection", endpoint), stableID("execution", endpoint)
}
