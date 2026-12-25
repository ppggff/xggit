package app

import (
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/historyread"
	"xggit/internal/searchterm"
)

// Page identifies the originating open page. The repository's main history is
// the destination; explicit owners never activate a different repository.
func (a *App) resolveHistoryLocation(args cmdexec.Args) (*historyLocationIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if a.workspacePanelOpen() {
		return nil, fmt.Errorf("请先关闭当前面板")
	}
	owner, source, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
	if err != nil {
		return nil, err
	}
	if owner.unavailable != nil {
		return nil, fmt.Errorf("仓库暂不可用，请重试")
	}
	p := source
	if source.repo.Location() != p.repo.Location() || args.Worktree != "" && args.Worktree != p.repo.Path {
		return nil, fmt.Errorf("工作区已变化，请重新选择")
	}
	target := strings.TrimSpace(args.Target)
	if target == "" || strings.ContainsRune(target, 0) {
		return nil, fmt.Errorf("请输入提交 ID、分支或 tag")
	}
	v := &historyLocationIntent{activate: a.current() == owner && owner.current() == source, owner: owner, source: source, origin: owner.current(), history: p, target: target, reference: target, originGuard: a.historyOwnerGuard(owner, source), historyGuard: a.historyOwnerGuard(owner, p)}
	if historyread.FixedRevision(target) {
		v.oid = target
	}
	if target == "HEAD" {
		v.oid = p.repo.Head
	}
	for _, r := range owner.refs {
		if r.Name == target {
			if !r.IsCommit() {
				return nil, fmt.Errorf("引用不指向提交，请查看标签详情")
			}
			v.oid, v.refKind = r.OID, r.Kind
			break
		}
	}
	if args.Revision != "" && (!historyread.FixedRevision(args.Revision) || v.oid == "" || args.Revision != v.oid) {
		return nil, fmt.Errorf("引用目标已变化，请重新查询")
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	return v, nil
}

func (a *App) resolveSearchLocation(args cmdexec.Args) (*historyLocationIntent, error) {
	if args.Mode != "" {
		return nil, nil
	}
	s, p, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil })
	if err != nil {
		return nil, err
	}
	kind := searchterm.Kind(args.Kind)
	if kind == "" {
		kind = p.draft.Kind()
	}
	if kind != "提交 ID / 引用" {
		return nil, nil
	}
	text := p.draft.Text()
	if args.Query != nil {
		text = *args.Query
	}
	v, err := a.resolveHistoryLocation(cmdexec.Args{Repository: a.repositoryCommandKey(s), Page: p.id, Target: text})
	if err == nil {
		copy := args
		v.searchInputs = &copy
	}
	return v, err
}
