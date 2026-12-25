package catalog

import (
	"errors"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

// Found is a repository that has been read where a source says it is.
type Found struct {
	Identity string
	Path     string // as Git names it
	Location string // as the application names it
	Name     string // for an entry that has none
}

// proposal is a change of the catalog that a command prepares, and saves only
// if the catalog and what the window submitted are still the same.
type proposal struct {
	store        *repocatalog.Store
	before, next repocatalog.Catalog
	submission   submission

	// What has to be read before the change is saved.
	candidate Draft
	location  string
	expected  string // identity of the repository there, if it is known
	executor  gitread.Executor
	observed  string // identity that has been found
	saved     bool
}

// propose begins a change of the catalog as it is now.
func propose(h Host, token string) (proposal, error) {
	if reason := Unavailable(h); reason != "" {
		return proposal{}, errors.New(reason)
	}
	c := h.Catalog()
	if err := c.checkToken(h, token); err != nil {
		return proposal{}, err
	}
	before := c.store.Snapshot()
	return proposal{store: c.store, before: before, next: before.Clone()}, nil
}

func (v *proposal) Before() repocatalog.Catalog { return v.before }

// Location is where the repository has to be read, and Expected whose it must
// be. That is empty for a repository that has not been read yet.
func (v *proposal) Location() string           { return v.location }
func (v *proposal) Expected() string           { return v.expected }
func (v *proposal) Executor() gitread.Executor { return v.executor }

func (v *proposal) FromWindow() bool { return v.submission.fromWindow }
func (v *proposal) Saved() bool      { return v.saved }

// lane keeps the commands apart that change the catalog.
func (v *proposal) lane() string {
	return cmdkernel.Key(v.before) + ":" + v.submission.key
}

func (v *proposal) sameStore(h Host) bool {
	return !h.Closing() && v.store != nil && h.Catalog().store == v.store
}

// ErrMoved tells that another repository is where a known one was.
var ErrMoved = errors.New("仓库身份已变化，原配置和页面保持")

func (v *proposal) found(r Found) error {
	if v.expected != "" && r.Identity != v.expected {
		return ErrMoved
	}
	v.observed = r.Identity
	return nil
}

// source describes the repository that was found, with the profiles that reach
// it. Those that the catalog lacks are added to it.
func (v *proposal) source(d Draft, next *repocatalog.Catalog, r Found) (repocatalog.Source, error) {
	execution, connection, err := d.Profiles(next, v.executor)
	if err != nil {
		return repocatalog.Source{}, err
	}
	s := repocatalog.Source{Kind: repocatalog.Kind(d.Kind), ExecutionID: execution, CanonicalIdentity: r.Identity, TargetObserved: true, WorktreeLocations: []string{v.location, r.Location}}
	if s.Kind == repocatalog.LocalGit {
		s.Local = &repocatalog.LocalLocation{Path: r.Path}
	} else {
		s.SSH = &repocatalog.SSHLocation{ConnectionID: connection, Path: r.Path}
	}
	return s, nil
}

// Written is a change that is in the catalog, and what follows from it for the
// window. The effects belong into the receipt that installs it.
type Written struct {
	Wrote   bool // the catalog, unless it said the same before
	Effects []cmdkernel.Effect
	install func(Host)
}

// Install shows what has been saved, within the commit of a command.
func (w Written) Install(h Host) { w.install(h) }

// save writes the change and reports whether there was one.
func (v *proposal) save() (after repocatalog.Catalog, changed bool, err error) {
	if cmdkernel.Key(v.before) != cmdkernel.Key(v.next) {
		changed = true
		if err = v.store.Update(v.before.Revision, nil, func(c *repocatalog.Catalog) error { *c = v.next.Clone(); return nil }); err != nil {
			return repocatalog.Catalog{}, false, &WriteError{err}
		}
	}
	return v.store.Snapshot(), changed, nil
}

// WriteError tells that the catalog could not be written.
type WriteError struct{ cause error }

func (e *WriteError) Error() string { return e.cause.Error() }
func (e *WriteError) Unwrap() error { return e.cause }

// sourceTarget describes a source for receipts, at one stage of a command.
func sourceTarget(c repocatalog.Catalog, ref repocatalog.Reference, command, phase string) cmdkernel.Target {
	fact := feature.DescribeCatalog(c)
	entry := c.Entries[ref.EntryID]
	source := entry.Sources[ref.SourceID]
	fact.EntryID, fact.SourceID, fact.Archived = ref.EntryID, ref.SourceID, entry.Archived
	fact.EntryName, fact.EntryGroup, fact.EntryFavorite, fact.ExecutionProfileID = entry.Name, entry.Group, entry.Favorite, source.ExecutionID
	return entryTarget(fact, feature.LifecycleSummary{Operation: command, Phase: phase, SourceID: ref.SourceID, Repository: source.CanonicalIdentity, Location: sourceaccess.Location(c, source)})
}

func entryTarget(fact feature.CatalogSummary, stage feature.LifecycleSummary) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.CatalogFact.Of(&fact), feature.LifecycleFact.Of(&stage)}}
}

var errUnread = errors.New("缺少仓库验证结果")
