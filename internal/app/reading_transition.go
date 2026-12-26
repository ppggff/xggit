package app

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Page-owned reading state. Requests are transient; only a successful swap is
// saved. These bounded scalar facts never contain file bodies or native views.
type readingSummary struct {
	Mode           string `json:"mode"`
	Side           string `json:"side"`
	Path           string `json:"path,omitempty"`
	SourceRevision string `json:"sourceRevision,omitempty"`
	SourcePath     string `json:"sourcePath,omitempty"`
	PendingMode    string `json:"pendingMode,omitempty"`
	PendingSide    string `json:"pendingSide,omitempty"`
}

var readingFact = cmdkernel.NewFact[readingSummary](310, "reading")

type readingTransitionIntent struct {
	comparison                              gitread.Comparison
	scope, path, sourceRevision, sourcePath string
	mode, side, nextMode, nextSide, preview int
	full                                    bool
	selection                               uint64
}

func detailModeName(mode int) string {
	if mode == 1 {
		return "tree"
	}
	return "changes"
}
func fileSideName(scope string, side int) string {
	if scope == "conflicts" {
		return []string{"worktree", "base", "ours", "theirs"}[min(max(side, 0), 3)]
	}
	if side == 1 {
		return "old"
	}
	return "new"
}
func availableFileSides(p *page) []string {
	if p.Scope == "conflicts" {
		return []string{"worktree", "base", "ours", "theirs"}
	}
	if p.Comparison.Old != "" {
		return []string{"new", "old"}
	}
	return []string{}
}
func readingValue(p *page) readingSummary {
	v := readingSummary{Mode: detailModeName(p.mode), Side: fileSideName(p.Scope, p.Side), Path: p.currentPath, SourceRevision: p.sourceRev, SourcePath: p.sourcePath}
	if p.detail.next.mode != nil {
		v.PendingMode = detailModeName(*p.detail.next.mode)
	}
	if p.detail.next.side != nil {
		v.PendingSide = fileSideName(p.Scope, *p.detail.next.side)
	}
	return v
}
func prepareReadingTransition(id string, args cmdexec.Args, p *page) (*readingTransitionIntent, error) {
	if id != "detail.mode" && id != "file.side" {
		return nil, nil
	}
	if reason := readingPageDisabled(p, id); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	v := &readingTransitionIntent{comparison: p.Comparison, scope: p.Scope, path: p.currentPath, sourceRevision: p.sourceRev, sourcePath: p.sourcePath, mode: p.mode, side: p.Side, nextMode: p.mode, nextSide: p.Side, preview: p.preview, full: p.fileBody.Full(), selection: p.selected.Revision()}
	if id == "detail.mode" {
		if args.Mode == "tree" {
			v.nextMode = 1
		} else {
			v.nextMode = 0
		}
	} else {
		found := false
		for i, side := range availableFileSides(p) {
			if side == args.Side {
				v.nextSide, found = i, true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("当前文件不支持此版本")
		}
	}
	return v, nil
}
func (v *readingTransitionIntent) matches(p *page) bool {
	return p != nil && p.Comparison == v.comparison && p.Scope == v.scope && p.currentPath == v.path && p.sourceRev == v.sourceRevision && p.sourcePath == v.sourcePath && p.mode == v.mode && p.Side == v.side && p.fileBody.Full() == v.full && p.selected.Revision() == v.selection
}
func (v *readingTransitionIntent) clearPending(p *page) {
	if p == nil {
		return
	}
	if p.detail.next.mode == &v.nextMode {
		p.dropDetailMode()
	}
	if p.detail.next.side == &v.nextSide {
		p.detail.next.side = nil
	}
}
func (v *readingTransitionIntent) target() readingSummary {
	return readingSummary{Mode: detailModeName(v.nextMode), Side: fileSideName(v.scope, v.nextSide), Path: v.path}
}
func (a *App) applyReadingTransition(l *readLifecycleIntent) error {
	v, p := l.reading, l.origin
	if !v.matches(p) || !l.guard.Matches(a.liveOpenPageGuard(l.owner, p)) {
		return fmt.Errorf("阅读目标已变化，请重新选择")
	}
	if v.mode == v.nextMode && v.side == v.nextSide {
		return nil
	}
	a.cancelKeyboardTransfer()
	before, after := readingValue(p), readingValue(p)
	if l.id == "detail.mode" {
		after.PendingMode = detailModeName(v.nextMode)
	} else {
		after.PendingSide = fileSideName(v.scope, v.nextSide)
	}
	if !a.publishReadModel(a.commands.active, "reading.requested", cmdkernel.Target{Facts: cmdkernel.Facts{readingFact.Of(&before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{readingFact.Of(&after)}}, func() {
		p.detailsHidden = false
		next := detailTarget{selected: p.detail.next.selected, path: p.detail.next.path, side: &v.nextSide}
		if l.id == "detail.mode" {
			next.path, next.mode, next.side = p.currentPath, &v.nextMode, nil
		}
		p.detail.park(next)
	}) {
		return fmt.Errorf("阅读请求已失效")
	}
	if l.id == "detail.mode" {
		a.readCommandDetail(a.commands.active, p)
		return nil
	}
	a.readFileSide(a.commands.active, p, v)
	return nil
}
