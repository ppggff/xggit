package app

// Cross-feature coordination. Bind the editor, pending Git scan and focus transfer to one
// page.

import (
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/graph"
)

type historyLocateResult = history.Matches

// The CLI adapter observes the same values as the native search bar.
type historyLocateState struct{ history.LocateView }

// The same result supplies both the ordered hits and the row highlights.
func (p *page) completeLocate(key string) *historyLocateResult {
	return p.scan.tracking.Complete(p.historyIndex, key)
}

func (p *page) historyLocate() historyLocateState {
	f := p.timeline.Find()
	return historyLocateState{p.scan.tracking.Locate(p.resolveLocate(f), p.historyIndex, p.historyFilter().Reading, history.ScanTask{Generation: p.scan.task.Seq, Busy: p.scan.task.Busy, Error: p.scan.task.Err})}
}
func (p *page) canStepHistoryFind() bool {
	if p.hasComparisonTable() {
		return history.LocalStep(p.historyFindResults())
	}
	l := p.historyLocate()
	return l.CanStep(p.locateSteps(l).Count())
}
func (p *page) locateSteps(l historyLocateState) history.Steps {
	return l.Steps(p.historyIndex, p.historyFindResults)
}

// All entry points use this preparation before publication. Rejection must
// leave the previous intent, result and timer intact.
func (p *page) historyLocateAction(args history.Plan, focus navigationFocus, after feature.PresentationSummary) (feature.PresentationSummary, func(), error) {
	if err := args.ValidateAction(); err != nil {
		return after, nil, err
	}
	l := p.historyLocate()
	plan, err := l.ActionFor(args, p.timeline, after, func(direction string) history.Move { return p.planLocateMove(l, direction) })
	if err != nil {
		return after, nil, err
	}
	return plan.After, func() {
		if plan.Reset {
			p.resetScan()
			if plan.Cancel {
				p.scan.tracking = history.Canceled(plan.Key)
			}
			p.historyFindIntent++
			p.historyFindRevision++
			p.clearFindReveal()
			return
		}
		p.historyFindIntent++
		p.applyLocateMove(plan.Move, focus)
	}, nil
}

func (p *page) planLocateMove(l historyLocateState, direction string) history.Move {
	return p.locateSteps(l).ResolveMove(p.timeline, direction, p.historyIndex, p.scan.tracking, p.enrich.state, func() *graph.CommitIndex { return historyProjection(p).Index() })
}

// Called only after command publication or on delivery of its queued step.
// A newer direction replaces a pending target, never the reader selection.
func (p *page) applyLocateMove(move history.Move, focus navigationFocus) {
	d := move.Delivery()
	if d.Queue {
		p.ensureLocateScan(p.resolveLocate(p.timeline.Find()))
		p.scan.tracking, p.scan.moveFocus = p.scan.tracking.WithStep(d.Direction), focus
	} else if d.Replace {
		p.dropLocateMove()
		if d.Read {
			p.scan.tracking, p.scan.moveFocus = p.scan.tracking.WithTarget(d.ID), focus
		}
		if d.Reveal {
			p.revealFindHit(d.ID, d.Row)
			return
		}
	}
	p.clearFindReveal()
}

func (p *page) clearFindReveal() {
	if p.historyFindReveal != 0 && p.historyFindReveal == p.historyRevealSerial {
		p.historyRevealIndex = -1
		p.historyFindReveal = 0
	}
}
