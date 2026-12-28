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
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if a.workspacePanelOpen() {
		return nil, fmt.Errorf("请先关闭当前面板")
	}
	owner, source, err := a.commandOwnerPage(cmdexec.Address{Repository: args.Repository, Page: args.Page}, func(p *page) bool { return p != nil })
	if err != nil {
		return nil, err
	}
	if owner.unavailable.Present() {
		return nil, fmt.Errorf("仓库暂不可用，请重试")
	}
	target, err := (history.LocateRequest{Target: args.Target, Worktree: args.Worktree, Revision: args.Revision}).Resolve(source.repo.Path, source.repo.Head, owner.refs)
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
	if args.Mode != "" {
		return nil, nil
	}
	s, p, err := a.commandOwnerPage(cmdexec.Address{Repository: args.Repository, Page: args.Page}, func(p *page) bool { return p != nil })
	if err != nil {
		return nil, err
	}
	text, locate := args.SearchDestination(p.timeline.Draft())
	if !locate {
		return nil, nil
	}
	v, err := a.resolveHistoryLocation(history.Plan{Repository: a.repositoryCommandKey(s), Page: p.ID(), Target: text})
	if err == nil {
		copy := args
		v.searchInputs = &copy
	}
	return v, err
}
