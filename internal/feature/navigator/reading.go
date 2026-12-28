package navigator

import (
	"iter"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// ComparisonTarget is the portable description. Older workspaces may store
// just a single revision and path. The side only belongs to a file.
func ComparisonTarget(t readtarget.ReadingTarget) *PageTarget {
	c := t.Comparison
	if c.Old == "" && (c.New == "" || t.SinglePath == "") {
		return nil
	}
	v := &PageTarget{Kind: pagekind.Compare, Comparison: &c, Scope: t.Scope, Path: t.SinglePath}
	if t.SinglePath != "" {
		v.Side = t.Side
	}
	return v
}

// ReadingLocator compares recents to open tabs without changing the identity
// serialized in the checkpoint. A live worktree may have a different HEAD now.
func ReadingLocator(kind pagekind.Kind, locator, path string, value *PageTarget) string {
	if kind.Traits().Comparison && path != "" && value != nil && value.Comparison != nil {
		c := *value.Comparison
		if c.Old == c.New && c.Fixed() {
			normalized := *value
			c.Old = ""
			normalized.Comparison = &c
			locator, _ = TargetKey(&normalized)
		} else if target, live := (readtarget.ReadingTarget{Comparison: c, Scope: value.Scope}).HeadScopedTarget(); live {
			normalized := *value
			normalized.Comparison, normalized.Scope = &target.Comparison, target.Scope
			locator, _ = TargetKey(&normalized)
		}
	}
	return locator
}

// The serialized locator is unchanged. Old checkpoints can spell a
// fixed file with only New or with identical Old and New revisions.
type ReadingKey struct {
	common, worktree string
	kind             pagekind.Kind
	locator, path    string
}

func KeyForReading(common, worktree string, kind pagekind.Kind, locator, path string, value *PageTarget) ReadingKey {
	return ReadingKey{common, worktree, kind, ReadingLocator(kind, locator, path, value), path}
}
func (v Record) ReadingKey() ReadingKey {
	return KeyForReading(v.Common, v.Worktree, v.PageKind, v.Target, v.Path, v.PageTarget)
}
func (k ReadingKey) Valid() bool { return k.locator != "" }
func (k ReadingKey) Matches(repo *gitread.Repo, kind pagekind.Kind, saved func() string, current func() ReadingKey) bool {
	if !k.Valid() || repo == nil || k.kind != kind || k.common != repo.Identity() || k.worktree != repo.Path {
		return false
	}
	if at := saved(); at != "" && at != repo.Location() {
		return false
	}
	return k == current()
}
func PreferReader[P comparable](best, candidate P, foreground, pending func(P) bool) bool {
	var absent P
	return best == absent || foreground(candidate) || !foreground(best) && pending(best) && !pending(candidate)
}
func ChooseReader[P comparable](tabs iter.Seq2[int, P], foreground func(P) bool, repo *gitread.Repo, source func(P) *gitread.Repo, saved func(P) string, matches, pending func(P) bool) P {
	var best P
	for _, tab := range tabs {
		if !readtarget.SameRepository(source(tab), repo) {
			continue
		}
		if at := saved(tab); at != "" && at != repo.Location() {
			continue
		}
		if !matches(tab) {
			continue
		}
		if foreground(tab) {
			return tab
		}
		if PreferReader(best, tab, foreground, pending) {
			best = tab
		}
	}
	return best
}
