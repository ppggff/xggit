package catalog

import (
	"fmt"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

// StartupSource freezes the target at the time the workspace asks to
// restore it. The caller independently checks the live store and binding.
type StartupSource struct {
	ref      repocatalog.Reference
	key      string
	Expected string
}

func StartupTarget(store *repocatalog.Store, location string, lookup func(string) (repocatalog.Reference, bool)) StartupSource {
	ref, ok := lookup(location)
	if !ok {
		return StartupSource{}
	}
	c := store.Snapshot()
	return StartupSource{ref: ref, key: sourceaccess.Key(c, ref), Expected: c.Entries[ref.EntryID].Sources[ref.SourceID].CanonicalIdentity}
}

func (v StartupSource) Ready(err error) error {
	if v.key == "" && v.ref.SourceID != "" {
		return fmt.Errorf("仓库来源不可用或已归档")
	}
	return err
}
func (v StartupSource) Current(store *repocatalog.Store) bool {
	return v.ref.SourceID == "" || store != nil && sourceaccess.Key(store.Snapshot(), v.ref) == v.key
}
func (v StartupSource) Accept(bound bool, requested, location string, repo *gitread.Repo) bool {
	return bound && repo != nil && location == requested && (v.Expected == "" || repo.Identity() == v.Expected)
}

// Exact startup paths take precedence over closed catalog readings. A
// saved linked worktree must never stand in for another location.
func StartupReading[S interface{ Location() string }](v StartupSource, path string, first func(string) (S, bool), closed func(repocatalog.Reference) (S, bool), copy func(S) (S, error)) (*S, error) {
	saved, ok := first(path)
	if !ok && v.ref.SourceID != "" {
		saved, ok = closed(v.ref)
		ok = ok && saved.Location() == path
	}
	if !ok {
		return nil, nil
	}
	clone, err := copy(saved)
	if err != nil {
		return nil, err
	}
	return &clone, nil
}
