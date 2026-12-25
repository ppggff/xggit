package readtarget

import "xggit/internal/gitread"

// Mutable reports a revision whose content can change under the same name.
func Mutable(rev string) bool {
	switch rev {
	case "WORKTREE", "INDEX", "STAGE1", "STAGE2", "STAGE3":
		return true
	}
	return false
}

// MutableComparison reports a comparison that includes such a side.
func MutableComparison(comp gitread.Comparison, scope string) bool {
	return scope != "" || comp.Scope != "" || Mutable(comp.Old) || Mutable(comp.New)
}
