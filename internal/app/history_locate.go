package app

// Cross-feature coordination. Bind the editor, pending Git scan and focus
// transfer to one page.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
)

type historyLocateResult = history.Matches

// A read-only view of the page's regular history search. The editor, the
// matching Git result and a requested jump have different lifetimes. In
// particular, an unfinished draft can still display the previous result,
// and a complete hit list can still be loading the body of one target.
type historyLocateState struct {
	*historyLocateConditions
	matches                 *historyLocateResult
	progress                *gitread.HistoryProgress
	status, action, failure string
	generation              uint64
	reading, waitForHits    bool
}

// The same result supplies both the ordered hits and the row highlights.
func (p *page) completeLocate(key string) *historyLocateResult {
	return p.scan.tracking.Complete(p.historyIndex, key)
}

func (p *page) historyLocate() historyLocateState {
	f := p.timeline.Find()
	l := historyLocateState{historyLocateConditions: p.resolveLocate(f), reading: p.historyFilter().reading}
	v := &p.scan
	if f.Enabled {
		l.matches, l.generation = p.completeLocate(l.key), v.task.Seq
	}
	view := history.LocationProgress{Enabled: f.Enabled, Invalid: l.draftErr != nil, Empty: l.key == "", Canceled: v.tracking.CanceledFor(l.key), Current: p.scanMatches(l.key),
		HasMatches: l.matches != nil, Pending: v.task.Busy || v.tracking.Pending() != "" || v.tracking.Step() != "", Reading: l.reading, Indexed: p.historyIndex != nil, Problem: v.tracking.Problem(v.task.Err)}
	status := view.Status()
	l.status, l.action, l.failure, l.waitForHits = status.Status, status.Action, status.Failure, status.WaitForHits
	if status.ShowProgress {
		l.progress = v.tracking.Progress()
	}
	return l
}

func (l historyLocateState) incomplete() bool {
	return l.status != "complete" && l.status != "inactive"
}

func (l historyLocateState) checkAction(action string) *feature.Rejection {
	return history.CheckLocateAction(l.status, l.action, action, l.reading)
}

func (l historyLocateState) canStep(count int) bool {
	return history.CanStep(l.checkAction("step") == nil, l.waitForHits, count)
}

func (p *page) canStepHistoryFind() bool {
	if p.hasComparisonTable() {
		return p.historyFindResults().Count() > 0
	}
	l := p.historyLocate()
	return l.canStep(p.locateSteps(l).Count())
}
func (p *page) locateSteps(l historyLocateState) history.Steps {
	steps := history.FindSteps(l.matches, l.waitForHits, p.historyIndex)
	if steps.NeedsLocal() {
		steps = steps.WithLocal(p.historyFindResults())
	}
	return steps
}

// All entry points use this preparation before publication. Rejection must
// leave the previous intent, result and timer intact.
func (p *page) historyLocateAction(args cmdexec.Args, focus navigationFocus, after feature.PresentationSummary) (feature.PresentationSummary, func(), error) {
	if err := historyEdit(args).ValidateAction(); err != nil {
		return after, nil, err
	}
	l := p.historyLocate()
	if err := l.checkAction(args.Mode); err != nil {
		return after, nil, err
	}
	if args.Direction == "" {
		key := l.key
		after.Serial++
		return after, func() {
			p.resetScan()
			if args.Mode == "cancel" {
				p.scan.tracking = history.Canceled(key)
			}
			p.historyFindIntent++
			p.historyFindRevision++
			p.clearFindReveal()
		}, nil
	}
	move := p.planLocateMove(l, args.Direction)
	after = move.After(p.timeline, after)
	return after, func() {
		p.historyFindIntent++
		p.applyLocateMove(move, focus)
	}, nil
}

func (p *page) planLocateMove(l historyLocateState, direction string) history.Move {
	move := p.locateSteps(l).Plan(p.timeline.Find().Current, direction)
	if move.Hit().ID != "" {
		move = move.At(p.timeline, historyProjection(p).index, p.historyIndex, p.scan.tracking, p.enrich.state)
	}
	return move
}

// Called only after command publication or on delivery of its queued step.
// A newer direction replaces a pending target, never the reader selection.
func (p *page) applyLocateMove(move history.Move, focus navigationFocus) {
	if move.Direction() != "" {
		p.ensureLocateScan(p.resolveLocate(p.timeline.Find()))
		p.scan.tracking, p.scan.moveFocus = p.scan.tracking.WithStep(move.Direction()), focus
	} else if hit := move.Hit(); hit.ID != "" {
		p.dropLocateMove()
		if move.NeedsRead() {
			p.scan.tracking, p.scan.moveFocus = p.scan.tracking.WithTarget(hit.ID), focus
		}
		if hit.Row >= 0 {
			p.revealFindHit(hit.ID, hit.Row)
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
