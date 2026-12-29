package detail

import (
	"xggit/internal/readtarget"
)

// PositionOf deliberately omits unrelated reading options from the guard.
func PositionOf(t readtarget.ReadingTarget, path, revision, source string, mode int, full bool, selection uint64) Position {
	return Position{Comparison: t.Comparison, Scope: t.Scope, Path: path, Revision: revision, SourcePath: source, Mode: mode, Side: t.Side, Full: full, Selection: selection}
}

func (p Position) Page(s State, mode, side *int, preview int) Page {
	return Page{State: s, Position: p, PendingMode: mode, PendingSide: side, Preview: preview}
}

func ClosedPage() Page { return Page{Unavailable: "目标仓库或页面已关闭，请重新选择"} }
func (p Page) WithAvailability(unavailable, window bool, conditions Conditions) Page {
	if unavailable {
		p.Unavailable = "仓库暂不可用，请重试"
	}
	p.Window, p.Conditions = window, conditions
	return p
}
