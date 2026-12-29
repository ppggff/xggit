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

// CommandTarget resolves an admission context without changing the active
// tab. A repository-scoped command also works on a repository with no page.
// A named page can never silently fall back to that repository's current page.
func CommandTarget[S, P any](needs bool, address cmdexec.Address, front func() *S, current func(*S) *P, repository func(string) (*S, error), explicit func(cmdexec.Address, func(*P) bool) (*S, *P, error)) (*S, *P, error) {
	if !needs || address.Page == "" && address.Repository == "" {
		owner := front()
		if owner == nil {
			return nil, nil, nil
		}
		return owner, current(owner), nil
	}
	if address.Page != "" {
		return explicit(address, func(*P) bool { return true })
	}
	owner, err := repository(address.Repository)
	if err != nil {
		return nil, nil, err
	}
	if owner == nil {
		return nil, nil, errors.New("目标仓库或页面已关闭，请重新选择")
	}
	return owner, current(owner), nil
}
