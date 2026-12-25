package readtarget

import (
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// SameRepository reports whether both were opened from one place. Their HEAD
// may differ.
func SameRepository(current, original *gitread.Repo) bool {
	return current != nil && original != nil && current.Identity() == original.Identity() && current.Location() == original.Location()
}

// SameComparison reports whether a result read from the original still answers
// the comparison. A working comparison may resolve a side through HEAD; one of
// captured object IDs stays valid when an unrelated branch advances.
func SameComparison(current, original *gitread.Repo, comparison gitread.Comparison, scope string) bool {
	if !SameRepository(current, original) {
		return false
	}
	return current.Head == original.Head || scope == "" && comparison.Scope == "" &&
		historyread.FixedRevision(comparison.New) && (comparison.Old == "" || historyread.FixedRevision(comparison.Old))
}
