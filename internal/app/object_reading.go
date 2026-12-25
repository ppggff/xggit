package app

import (
	"xggit/internal/address"
	"xggit/internal/historyread"
)

// Change list entries describe a whole change. A displayed or selected
// diff also names its side. Always look up a rename by its change-row path.
func fixedDiffAddress(repo objectRepo, emptyTree, old, next, path string) (address.Address, bool) {
	if path == "" || old == next || !historyread.FixedRevision(next) || next == emptyTree {
		return address.Address{}, false
	}
	loc := gitAddress(repo, "diff/"+path)
	if old != "" && old == emptyTree {
		return loc.With("commit", next), true
	}
	if !historyread.FixedRevision(old) {
		return address.Address{}, false
	}
	return loc.With("old", old).With("new", next), true
}

func (d displayedTarget) fixedAddress(repo objectRepo, emptyTree string) (address.Address, bool) {
	switch d.kind {
	case "diff":
		if loc, ok := fixedDiffAddress(repo, emptyTree, d.old, d.new, d.listPath); ok {
			return loc.With("side", d.side), true
		}
	case "file":
		return fixedDiffAddress(repo, emptyTree, d.old, d.new, d.listPath)
	case "source":
		if d.path != "" && historyread.FixedRevision(d.version) {
			return gitAddress(repo, "blob/"+d.path).With("rev", d.version), true
		}
	}
	return address.Address{}, false
}
