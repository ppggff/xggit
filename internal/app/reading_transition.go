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

func detailPosition(p *page) detail.Position {
	return detail.PositionOf(p.ReadingTarget(), p.CurrentPath(), p.SourceRevision(), p.SourcePath(), p.Mode(), p.fileBody.Full(), p.timeline.Selected().Revision())
}
func describedDetail(p *page) detail.Page {
	next := p.detail.Next()
	return detailPosition(p).Page(p.info, next.Mode, next.Side, p.Preview())
}
func readingValue(p *page) readingSummary { return describedDetail(p).Reading() }
func (h *detailHost) DetailPage() detail.Page {
	p := h.page
	if h.owner == nil || p == nil || !h.owner.pages.Contains(p) {
		return detail.ClosedPage()
	}
	return describedDetail(p).WithAvailability(h.owner.unavailable.Present(), h.a.win != nil || h.a.uiPost != nil, detailConditions(p))
}
func (h *detailHost) CaptureDetail() { h.page.captureBodyComponentPose() }

func (v *readingTransitionIntent) matches(p *page) bool {
	return p != nil && v.change.Matches(detailPosition(p))
}
func (v *readingTransitionIntent) clearPending(p *page) {
	if p == nil {
		return
	}
	if p.detail.Next().Mode == &v.nextMode {
		p.installPendingDetail(p.detail.DropMode())
	}
	if p.detail.Next().Side == &v.nextSide {
		p.installPendingDetail(p.detail.ClearSide())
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
	changeMode := change.ModeChange()
	a.cancelKeyboardTransfer()
	if !a.publishReadModel(e, "reading.requested", cmdkernel.Target{Facts: cmdkernel.Facts{readingFact.Of(&before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{readingFact.Of(&after)}}, func() {
		p.info = p.info.WithHidden(false)
		p.installPendingDetail(p.detail.Transition(changeMode, p.CurrentPath(), &v.nextMode, &v.nextSide))
	}) {
		return false
	}
	if changeMode {
		a.readCommandDetail(e, p)
	} else {
		a.readFileSide(e, p, v)
	}
	return true
}
