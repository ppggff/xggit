package app

// Cross-feature coordination. Translate a displayed reading side into a stable object
// address.

import (
	"xggit/internal/address"
	"xggit/internal/feature/cli"
)

func (d displayedTarget) objectAddress() cli.ReadingAddress {
	return cli.ReadingAddress{ViewTarget: d.cliTarget(), ListPath: d.listPath}
}
func (d displayedTarget) fixedAddress(repo objectRepo, emptyTree string) (address.Address, bool) {
	return d.objectAddress().FixedAddress(repo.Repository, emptyTree)
}
