package app

// Cross-feature coordination. Resolve the originating page and the history tab that may
// receive the location.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
)

// Page identifies the originating open page. The repository's main history is
// the destination; explicit owners never activate a different repository.
func (a *App) resolveHistoryLocation(args history.Plan) (*historyLocationIntent, error) {
	if err := history.LocationAvailable(a.closing, !a.closing && a.workspacePanelOpen()); err != nil {
		return nil, err
	}
	owner, source, err := a.commandOwnerPage(cmdexec.Address{Repository: args.Repository, Page: args.Page}, func(p *page) bool { return p != nil })
	if err != nil {
		return nil, err
	}
	if owner.unavailable.Present() {
		return nil, fmt.Errorf("仓库暂不可用，请重试")
	}
	target, err := args.Destination(source.repo.Path, source.repo.Head, owner.refs)
	if err != nil {
		return nil, err
	}
	guard := a.historyOwnerGuard(owner, source)
	v := &historyLocationIntent{activate: a.current() == owner && owner.current() == source, owner: owner, source: source, origin: owner.current(), history: source,
		target: target.Target, reference: target.Target, oid: target.OID, refKind: target.RefKind, originGuard: guard, historyGuard: guard}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	return v, nil
}

func (a *App) resolveSearchLocation(args history.Plan) (*historyLocationIntent, error) {
	if !args.MayLocate() {
		return nil, nil
	}
	s, p, err := a.commandOwnerPage(cmdexec.Address{Repository: args.Repository, Page: args.Page}, func(p *page) bool { return p != nil })
	if err != nil {
		return nil, err
	}
	request, locate := args.SearchLocation(p.timeline.Draft())
	if !locate {
		return nil, nil
	}
	request.Repository, request.Page = a.repositoryCommandKey(s), p.ID()
	v, err := a.resolveHistoryLocation(request)
	if err == nil {
		copy := args
		v.searchInputs = &copy
	}
	return v, err
}
