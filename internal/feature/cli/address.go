package cli

import (
	"xggit/internal/address"
	"xggit/internal/historyread"
)

// Change list entries describe a whole change. A displayed or selected
// diff also names its side. Always look up a rename by its change-row path.
func FixedDiffAddress(repo Repository, emptyTree, old, next, path string) (address.Address, bool) {
	if path == "" || old == next || !historyread.FixedRevision(next) || next == emptyTree {
		return address.Address{}, false
	}
	loc := GitAddress(repo, "diff/"+path)
	if old != "" && old == emptyTree {
		return loc.With("commit", next), true
	}
	if !historyread.FixedRevision(old) {
		return address.Address{}, false
	}
	return loc.With("old", old).With("new", next), true
}
