package cli

import (
	"slices"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

// Sources borrows the current catalog and reference index for a single
// admission. Only the resolved SourceBinding leaves the owner thread.
type Sources struct {
	references *ReferenceBook
	catalog    *repocatalog.Store
	executor   gitread.Executor
}

func (b *ReferenceBook) Sources(catalog *repocatalog.Store, executor gitread.Executor) Sources {
	return Sources{references: b, catalog: catalog, executor: executor}
}

func (s Sources) Default(repository string) (SourceBinding, error) {
	return s.binding(repository, repository)
}
func (s Sources) binding(repository, keyID string) (SourceBinding, error) {
	if s.catalog == nil {
		return SourceBinding{}, TodoError("repository_unavailable", "repository_unavailable")
	}
	c := s.catalog.Snapshot()
	ref, entry, source, err := c.Lookup(keyID)
	if err != nil || entry.ID != repository || entry.Archived {
		return SourceBinding{}, TodoError("repository_unavailable", "repository_unavailable")
	}
	executor, err := sourceaccess.Executor(c, ref, s.executor)
	key := sourceaccess.Key(c, ref)
	if err != nil || key == "" || source.CanonicalIdentity == "" {
		return SourceBinding{}, TodoError("capability_unavailable", "capability_unavailable")
	}
	return SourceBinding{Ref: ref, Key: key, Location: sourceaccess.Location(c, source), Identity: source.CanonicalIdentity, Executor: executor}, nil
}

func (s Sources) At(repo, source, location string) (SourceBinding, error) {
	current, err := s.binding(repo, source)
	if err != nil || location == current.Location {
		return current, err
	}
	c := s.catalog.Snapshot()
	if !slices.Contains(c.Entries[repo].Sources[source].WorktreeLocations, location) {
		return SourceBinding{}, TodoError("worktree_unavailable", "unregistered worktree")
	}
	current.Location = location
	return current, nil
}
func (s Sources) Current(repo string, before SourceBinding) bool {
	current, err := s.At(repo, before.Ref.SourceID, before.Location)
	return err == nil && current == before
}

// Resolve a Git reference against the exact source used to create it.
// Discussion and saved-item addresses resolve the registered default.
func (s Sources) forRef(repository, ref string) (SourceBinding, error) {
	if !IsGitRef(ref) {
		return s.Default(repository)
	}
	v, err := s.references.Reference(ref)
	return v.Binding, err
}
