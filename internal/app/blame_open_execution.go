package app

import (
	"fmt"
	"xggit/internal/blamestate"
	"xggit/internal/cmdexec"
)

func (a *App) resolveBlameOpen(args cmdexec.Args) (*historyLocationIntent, error) {
	if a.workspaceModalOpen() {
		return nil, fmt.Errorf("请先关闭当前面板")
	}
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	s, p, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil && p.kind == "blame" })
	if err != nil {
		return nil, err
	}
	if s.unavailable != nil || p.restorePending() || p.historyJob.Busy {
		return nil, fmt.Errorf("请等待读取完成")
	}
	row, err := blameRowForLine(p, args.Line)
	if err != nil {
		return nil, err
	}
	l := p.blame.Lines()[row]
	if !blamestate.Navigable(l.OID) {
		return nil, fmt.Errorf("该行尚无可定位的提交")
	}
	if args.Target != "" && args.Target != l.OID {
		return nil, fmt.Errorf("Blame 行的提交已变化，请重新查询")
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	return &historyLocationIntent{activate: a.current() == s && s.current() == p, blame: true, owner: s, source: p, origin: p, history: p, originGuard: a.historyOwnerGuard(s, p), historyGuard: a.historyOwnerGuard(s, p), revision: p.sourceRev, path: p.currentPath, oid: l.OID, row: row, line: l.Line, sourceGeneration: p.historyJob.Seq}, nil
}
