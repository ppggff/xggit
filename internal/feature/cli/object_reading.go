package cli

import (
	"xggit/internal/address"
	"xggit/internal/historyread"
)

// ReadingAddress keeps the listed change path separate from a source path
// on either side of a rename.
type ReadingAddress struct {
	ViewTarget
	ListPath string
}

func (d ReadingAddress) FixedAddress(repo Repository, emptyTree string) (address.Address, bool) {
	listPath := d.ListPath
	switch d.Kind {
	case "diff":
		if loc, ok := FixedDiffAddress(repo, emptyTree, d.Old, d.New, listPath); ok {
			return loc.With("side", d.Side), true
		}
	case "file":
		return FixedDiffAddress(repo, emptyTree, d.Old, d.New, listPath)
	case "source":
		if d.Path != "" && historyread.FixedRevision(d.Version) {
			return GitAddress(repo, "blob/"+d.Path).With("rev", d.Version), true
		}
	}
	return address.Address{}, false
}
