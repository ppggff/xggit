package catalog

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

const ActivateCommand = "catalog.activate"
const observedSource = "catalog.source.observed"

// Route remembers how a source is reached, for what reads it. It ends once the
// source, its profiles or the choice of its entry change.
type Route struct {
	store *repocatalog.Store
	ref   repocatalog.Reference
	key   string
}

// RouteTo is the way to a source as it is now.
func (c *Engine) RouteTo(ref repocatalog.Reference) (Route, error) {
	v := Route{store: c.store, ref: ref, key: sourceaccess.Key(c.Snapshot(), ref)}
	if v.key == "" {
		return Route{}, fmt.Errorf("仓库来源合同不完整")
	}
	return v, nil
}

func (v Route) Reference() repocatalog.Reference { return v.ref }

// Holds reports whether the source is still reached the same way.
func (v Route) Holds(h Host) bool {
	return !h.Closing() && v.store != nil && h.Catalog().store == v.store && v.key != "" && sourceaccess.Key(v.store.Snapshot(), v.ref) == v.key
}

// Opening is a source that a command opens.
type Opening struct {
	Route
	location, expected string
}

func PrepareOpening(h Host, repository, token string) (*Opening, error) {
	p, err := propose(h, token)
	if err != nil {
		return nil, err
	}
	ref, entry, source, err := p.before.Lookup(repository)
	if err != nil {
		return nil, err
	}
	if entry.Archived {
		return nil, fmt.Errorf("请先恢复已归档条目")
	}
	route, err := h.Catalog().RouteTo(ref)
	if err != nil {
		return nil, err
	}
	return &Opening{Route: route, location: sourceaccess.Location(p.before, source), expected: source.CanonicalIdentity}, nil
}

// Location is where the repository has to be read, and Expected whose it must
// be. That is empty for a repository that has not been read yet.
func (v *Opening) Location() string { return v.location }
func (v *Opening) Expected() string { return v.expected }

// Reopen reads the source where it was last read, which can be another worktree
// of the same repository.
func (v *Opening) Reopen(path string) { v.location = path }

func (*Opening) WriteStages() feature.EffectPlan { return openEntry }

// Observed writes down what has been found where the source is. The source can
// become one with another that turns out to be the same repository.
func (v *Opening) Observed(command string, r Found) (Written, error) {
	c := v.store.Snapshot()
	source := c.Entries[v.ref.EntryID].Sources[v.ref.SourceID]
	known := sourceaccess.Location(c, source)
	source.CanonicalIdentity, source.TargetObserved = r.Identity, true
	if source.Local != nil {
		source.Local = &repocatalog.LocalLocation{Path: r.Path}
	} else {
		ssh := *source.SSH
		ssh.Path = r.Path
		source.SSH = &ssh
	}
	p := proposal{store: v.store, before: c, next: c.Clone()}
	ref, err := p.next.RegisterObserved(source, []string{v.location, r.Location, known})
	if err != nil {
		return Written{}, err
	}
	after, changed, err := p.save()
	if err != nil {
		return Written{}, err
	}
	w := Written{Wrote: changed, install: func(Host) { v.ref, v.key = ref, sourceaccess.Key(after, ref) }}
	if changed {
		w.Effects = []cmdkernel.Effect{{Kind: observedSource, Before: sourceTarget(c, v.ref, command, "registered"), After: sourceTarget(after, ref, command, "observed")}}
	}
	return w, nil
}
