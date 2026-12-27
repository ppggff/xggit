package navigator

import (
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
