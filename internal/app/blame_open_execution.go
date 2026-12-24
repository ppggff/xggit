package app

import (
	"fmt"
	"xggit/internal/blamestate"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/pagekind"
)

func (a *App) resolveBlameOpen(args cmdexec.Args) (*historyLocationIntent, error) {
	if a.workspaceModalOpen() {
		return nil, fmt.Errorf("请先关闭当前面板")
	}
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	s, p, err := a.commandOwnerPage(args, func(p *page) bool { return p != nil && p.kind == pagekind.Blame })
	if err != nil {
		return nil, err
	}
	if s.unavailable != nil || p.restorePending() || p.primaryJob.Busy {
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
	origin := &blameOrigin{revision: p.sourceRev, path: p.currentPath, oid: l.OID, line: l.Line, row: row, read: p.primaryJob.Seq}
	return &historyLocationIntent{activate: a.current() == s && s.current() == p, line: origin, owner: s, source: p, origin: p, history: p, originGuard: a.historyOwnerGuard(s, p), historyGuard: a.historyOwnerGuard(s, p), oid: l.OID}, nil
}

// blameOrigin is the line of one Blame result whose commit is being opened.
type blameOrigin struct {
	revision, path, oid string
	line, row           int
	read                uint64
}

// shownBy reports whether the page still shows that line of that result.
func (v *blameOrigin) shownBy(p *page) bool {
	lines := p.blame.Lines()
	return p.sourceRev == v.revision && p.currentPath == v.path && p.primaryJob.Seq == v.read && v.row < len(lines) && lines[v.row].OID == v.oid && lines[v.row].Line == v.line
}

func (a *App) selectBlameOrigin(e *cmdexec.Execution, v *historyLocationIntent) error {
	before := e.Kernel.Result.Target.Clone()
	before.Line, before.ObjectIDs = v.source.blame.SelectedLine(), nil
	if line, ok := v.source.blame.Selected(); ok {
		before.ObjectIDs = []string{line.OID}
	}
	return e.Kernel.Commit(a.liveLocationOrigin(v), []cmdkernel.Effect{{Kind: "blame.line.selected", Before: before, After: e.Kernel.Result.Target}}, func() cmdkernel.StateToken {
		v.source.blame.Select(v.line.row)
		return a.uiStateToken()
	})
}

// opensFromBlame reports a command that is still opening the commit of a line
// this page shows.
func opensFromBlame(e *cmdexec.Execution, p *page) bool {
	v := locateOf(e)
	return v != nil && v.line != nil && v.source == p && e.Kernel.Running()
}
