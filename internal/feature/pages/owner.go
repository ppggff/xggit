package pages

import (
	"errors"
	"xggit/internal/cmdexec"
)

// Only repository-scoped requests may fall back to their current page.
func ResolveOwner[R, P comparable](args cmdexec.Address, accepts func(P) bool, explicit func(cmdexec.Address, func(P) bool) (R, P, error), lookup func(string) (R, error), current func(R) P) (R, P, error) {
	if args.Page != "" {
		return explicit(args, accepts)
	}
	var noRepo R
	var zero P
	owner, err := lookup(args.Repository)
	if err != nil {
		return noRepo, zero, err
	}
	if owner != noRepo {
		if p := current(owner); p != zero && accepts(p) {
			return owner, current(owner), nil
		}
	}
	return noRepo, zero, errors.New("当前页面不支持此阅读操作")
}
