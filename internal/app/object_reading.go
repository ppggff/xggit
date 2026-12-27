package app

// Cross-feature coordination. Translate a displayed reading side into a stable object
// address.

import (
	"xggit/internal/address"
	"xggit/internal/feature/cli"
	"xggit/internal/historyread"
)

func (d displayedTarget) fixedAddress(repo objectRepo, emptyTree string) (address.Address, bool) {
	switch d.kind {
	case "diff":
		if loc, ok := cli.FixedDiffAddress(repo.Repository, emptyTree, d.old, d.new, d.listPath); ok {
			return loc.With("side", d.side), true
		}
	case "file":
		return cli.FixedDiffAddress(repo.Repository, emptyTree, d.old, d.new, d.listPath)
	case "source":
		if d.path != "" && historyread.FixedRevision(d.version) {
			return cli.GitAddress(repo.Repository, "blob/"+d.path).With("rev", d.version), true
		}
	}
	return address.Address{}, false
}
