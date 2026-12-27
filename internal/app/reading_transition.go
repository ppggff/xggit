package app

// Cross-feature coordination. Coordinate detail mode, file side and the reading position
// retained across the transition.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/detail"
)

// detailHost binds detail changes to the original page. The pending mode
// and side use per-execution identities in the page's wait slot.
type detailHost struct{ pageHost }
type readingSummary = detail.Reading

var readingFact = detail.ReadingFact

func transitionOf(e *cmdexec.Execution) *detail.Transition {
	return cmdexec.ValueOf[detail.Transition](e)
}

type readingTransitionIntent struct {
	change             *detail.Transition
	nextMode, nextSide int
}

func detailModeName(mode int) string             { return detail.ModeName(mode) }
func fileSideName(scope string, side int) string { return detail.SideName(scope, side) }
func availableFileSides(p *page) []string        { return detail.Sides(p.Scope, p.Comparison.Old) }
func detailPosition(p *page) detail.Position {
	return detail.Position{Comparison: p.Comparison, Scope: p.Scope, Path: p.currentPath, Revision: p.sourceRev, SourcePath: p.sourcePath, Mode: p.mode, Side: p.Side, Full: p.fileBody.Full(), Selection: p.timeline.Selected().Revision()}
}
func describedDetail(p *page) detail.Page {
	return detail.Page{State: p.info, Position: detailPosition(p), PendingMode: p.detail.next.mode, PendingSide: p.detail.next.side, Preview: p.preview}
}
func readingValue(p *page) readingSummary { return describedDetail(p).Reading() }
func (h *detailHost) DetailPage() detail.Page {
	p := h.page
	if h.owner == nil || p == nil || !h.owner.pages.Contains(p) {
		return detail.Page{Unavailable: "目标仓库或页面已关闭，请重新选择"}
	}
	v := describedDetail(p)
	if h.owner.unavailable.Present() {
		v.Unavailable = "仓库暂不可用，请重试"
	}
	v.Window = h.a.win != nil || h.a.uiPost != nil
	v.Conditions = detailConditions(p)
	return v
}
func (h *detailHost) CaptureDetail() { h.page.captureBodyComponentPose() }

func (v *readingTransitionIntent) matches(p *page) bool {
	return p != nil && v.change.Matches(detailPosition(p))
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

func (h *detailHost) SetLayout(e *cmdexec.Execution, s detail.State, before, after feature.PresentationSummary) bool {
	return h.a.publishReadModel(e, "reading.presentation.applied", cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&after)}}, func() {
		h.a.cancelKeyboardTransfer()
		h.page.info = s
	})
}

func (h *detailHost) BeginTransition(e *cmdexec.Execution, change *detail.Transition, before, after detail.Reading) bool {
	a, p := h.a, h.page
	l := lifecycleOf(e)
	if l == nil || l.origin != p || l.reading == nil || l.reading.change != change {
		return false
	}
	v := l.reading
	a.cancelKeyboardTransfer()
	if !a.publishReadModel(e, "reading.requested", cmdkernel.Target{Facts: cmdkernel.Facts{readingFact.Of(&before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{readingFact.Of(&after)}}, func() {
		p.info = p.info.WithHidden(false)
		next := detailTarget{selected: p.detail.next.selected, path: p.detail.next.path, side: &v.nextSide}
		if change.ModeChange() {
			next.path, next.mode, next.side = p.currentPath, &v.nextMode, nil
		}
		p.detail.park(next)
	}) {
		return false
	}
	if change.ModeChange() {
		a.readCommandDetail(e, p)
	} else {
		a.readFileSide(e, p, v)
	}
	return true
}
