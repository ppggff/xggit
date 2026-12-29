package catalog

import (
	"iter"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

// Repository is a synchronous, read-only view of one open source. Placeholders
// retain the source they used even while the Git identity cannot be verified.
type Repository struct {
	Repo          *gitread.Repo
	OfflineSource string
}

func (v Repository) Reference(store *repocatalog.Store) (repocatalog.Reference, bool) {
	if store == nil {
		return repocatalog.Reference{}, false
	}
	var keys [3]string
	n := 0
	if v.OfflineSource != "" {
		keys[n] = v.OfflineSource
		n++
	}
	if v.Repo != nil {
		keys[n], keys[n+1] = v.Repo.Identity(), v.Repo.Location()
		n += 2
	}
	return store.ResolveFirst(keys[:n]...)
}

// Commands accept both a Git identity and the stable IDs of this exact source.
func (v Repository) Matches(store *repocatalog.Store, key string) bool {
	if v.Repo.Identity() == key {
		return true
	}
	if store == nil {
		return false
	}
	requested, ok := store.ResolveFirst(key)
	current, found := v.Reference(store)
	return ok && found && requested == current
}

func ReadingMatches(store *repocatalog.Store, repo *gitread.Repo, path, source string) bool {
	if path != repo.Location() {
		return false
	}
	if source == "" || store == nil {
		return true
	}
	c := store.Snapshot()
	wanted, ok := c.Resolve(source)
	actual, found := c.Resolve(repo.Identity())
	return ok && found && wanted == actual
}

// Locations exposes only the paths and repositories needed for one
// synchronous query, without lending out a writable tab or worktree slice.
type Locations[S, P any] struct {
	Repository     func(S) *gitread.Repo
	WorktreeCount  func(S) int
	WorktreePath   func(S, int) string
	Pages          func(S) iter.Seq2[int, P]
	PageRepository func(P) *gitread.Repo
}

// Lookup consults worktrees and then pages only after a direct miss. A
// mapping installed during that search still wins over the fallback owner.
func Lookup[S, P any](store *repocatalog.Store, location string, sessions iter.Seq2[int, S], v Locations[S, P]) (repocatalog.Reference, bool) {
	if store == nil {
		return repocatalog.Reference{}, false
	}
	if ref, ok := store.ResolveFirst(location); ok {
		return ref, true
	}
	return v.lookupFallback(store, location, sessions)
}

// Keep iterator closures and their captured results off the direct-hit path.
func (v Locations[S, P]) lookupFallback(store *repocatalog.Store, location string, sessions iter.Seq2[int, S]) (repocatalog.Reference, bool) {
	for _, s := range sessions {
		repo := v.Repository(s)
		for j := range v.WorktreeCount(s) {
			if repo.At(v.WorktreePath(s, j)) == location {
				return store.ResolveFirst(location, repo.Identity())
			}
		}
		for _, p := range v.Pages(s) {
			if v.PageRepository(p).Location() == location {
				return store.ResolveFirst(location, repo.Identity())
			}
		}
	}
	return repocatalog.Reference{}, false
}

func OpenSources[S any](sessions iter.Seq2[int, S], resolve func(S) (repocatalog.Reference, bool)) []repocatalog.Reference {
	var out []repocatalog.Reference
	for _, s := range sessions {
		if ref, ok := resolve(s); ok {
			out = append(out, ref)
		}
	}
	return out
}

func ConfiguredExecutor(store *repocatalog.Store, location string, lookup func(string) (repocatalog.Reference, bool), fallback func() gitread.Executor) (gitread.Executor, bool) {
	ref, ok := lookup(location)
	if !ok {
		return gitread.Executor{}, false
	}
	executor, err := sourceaccess.Executor(store.Snapshot(), ref, fallback())
	return executor, err == nil
}

// A rename or loss of management must clear any prior session alias.
func ManagedName(c repocatalog.Catalog, identity string) string {
	if ref, ok := c.Resolve(identity); ok {
		if e := c.Entries[ref.EntryID]; e.Managed {
			return e.Name
		}
	}
	return ""
}

func SessionKey(ref repocatalog.Reference) string { return ref.EntryID + "/" + ref.SourceID }

// RecentRepositories moves only this location to the front. Older
// entries retain their order, including duplicates unrelated to this visit.
func RecentRepositories(prior []string, location string) []string {
	next := make([]string, 1, min(len(prior)+1, 20))
	next[0] = location
	for _, p := range prior {
		if len(next) == 20 {
			break
		}
		if p != location {
			next = append(next, p)
		}
	}
	return next
}
