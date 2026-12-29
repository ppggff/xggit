package catalog

import (
	"maps"
	"sort"

	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

// SavedSource exposes only the identity and selection weight of a session.
// Page contents, editor state and the workspace wire format remain opaque.
type SavedSource[S any] interface {
	Source() string
	Location() string
	CatalogEntry() (string, int)
	WithCatalogSource(repocatalog.Reference) S
}

// Readings owns the inactive per-source records. Installation transfers a
// detached workspace map. Capture copies the index for synchronous encoding,
// leaving the immutable session payloads to the workspace codec.
// The host contracts restrict both operations to their exact checkpoint sites.
type Readings[S SavedSource[S]] struct{ byKey map[string]S }

func (r *Readings[S]) Install(records map[string]S) { r.byKey = records }
func (r Readings[S]) Capture() map[string]S         { return maps.Clone(r.byKey) }
func (r Readings[S]) Keys() []string {
	keys := make([]string, 0, len(r.byKey))
	for k := range r.byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
func (r *Readings[S]) initialize() {
	if r.byKey == nil {
		r.byKey = map[string]S{}
	}
}
func (r *Readings[S]) Remember(sessions []S, location string) {
	r.initialize()
	for _, s := range sessions {
		if s.Location() == location && s.Source() != "" {
			entry, _ := s.CatalogEntry()
			r.byKey[SessionKey(repocatalog.Reference{EntryID: entry, SourceID: s.Source()})] = s
			return
		}
	}
}
func (r Readings[S]) Find(ref repocatalog.Reference, snapshot func() repocatalog.Catalog) (S, bool) {
	if saved, ok := r.byKey[SessionKey(ref)]; ok {
		return saved, true
	}
	c := snapshot()
	for _, saved := range r.byKey {
		if current, ok := c.Resolve(saved.Source()); ok && current == ref {
			return saved, true
		}
	}
	var zero S
	return zero, false
}
func (r *Readings[S]) Forget(store *repocatalog.Store, location string) {
	if store == nil {
		return
	}
	c := store.Snapshot()
	ref, ok := c.Resolve(location)
	if !ok {
		return
	}
	for key, saved := range r.byKey {
		if other, ok := c.Resolve(saved.Source()); ok && other == ref {
			delete(r.byKey, key)
		}
	}
}

// Restore keeps archived and non-default sources inactive. Prefer the most
// complete already-open reading for each replacement, then an inactive one.
// When neither exists, open the default at its catalog location. Explicit
// source identity wins over a path alias, including when an entry moved.
func (r *Readings[S]) Restore(c repocatalog.Catalog, open []S, active string, empty func(string) S) ([]S, string) {
	resolve := func(saved S) (repocatalog.Reference, bool) {
		ref, ok := c.Resolve(saved.Source())
		if !ok {
			ref, ok = c.Resolve(saved.Location())
		}
		return ref, ok
	}
	preferred := map[string]S{}
	for _, saved := range open {
		if ref, ok := resolve(saved); ok && c.Entries[ref.EntryID].DefaultSourceID == ref.SourceID {
			prior, exists := preferred[ref.EntryID]
			_, count := saved.CatalogEntry()
			if !exists {
				preferred[ref.EntryID] = saved
				continue
			}
			if _, old := prior.CatalogEntry(); count > old {
				preferred[ref.EntryID] = saved
			}
		}
	}
	var sessions []S
	seen := map[string]bool{}
	for _, saved := range open {
		ref, ok := resolve(saved)
		if ok {
			entry := c.Entries[ref.EntryID]
			if entry.Archived || ref.SourceID != entry.DefaultSourceID {
				r.initialize()
				r.byKey[SessionKey(ref)] = saved.WithCatalogSource(ref)
				if entry.Archived {
					continue
				}
				selected := repocatalog.Reference{EntryID: entry.ID, SourceID: entry.DefaultSourceID}
				replacement, found := preferred[entry.ID]
				if !found {
					replacement, found = r.Find(selected, func() repocatalog.Catalog { return c })
				}
				if !found {
					replacement = empty(sourceaccess.Location(c, entry.Sources[entry.DefaultSourceID])).WithCatalogSource(selected)
				}
				if active == saved.Location() {
					active = replacement.Location()
				}
				saved = replacement
			}
			if seen[entry.ID] {
				continue
			}
			seen[entry.ID] = true
		}
		sessions = append(sessions, saved)
	}
	return sessions, active
}
