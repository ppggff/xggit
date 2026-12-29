package app

// Cross-feature coordination. Keep locate work and optional previews attached to their page,
// generation and focus.

import (
	"context"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"

	"github.com/egoist/mygo/ui"
)

type historyScan struct {
	task      cmdexec.Slot
	tracking  history.Tracker
	moveFocus navigationFocus
}

func (p *page) ownsLocateScan(key string) bool {
	f := p.timeline.Find()
	return p.scan.tracking.Owns(p.historyIndex, key, p.resolveLocate(f).Key(), f.Enabled)
}
func (p *page) invalidateLocateIndex() {
	f := p.timeline.Find()
	if !p.scan.tracking.Stopped() || !p.scan.tracking.KeepCancellation(f.Enabled, p.resolveLocate(f).Key()) {
		p.resetScan()
	}
}

func (p *page) resetScan() {
	p.scan.task.Stop()
	p.scan.task.Reset()
	p.scan = historyScan{task: p.scan.task}
}

// Bind a queued direction to exactly one query and index. Replacing either
// discards the old move even if the page was restored without a find command.
func (p *page) ensureLocateScan(q *historyLocateConditions) {
	if !q.NeedsScan(p.scan.tracking, p.historyIndex) {
		return
	}
	p.resetScan()
	p.scan.tracking = history.Track(q.Key(), p.historyIndex, p.historyMatchers.Subject(q), time.Now())
}
func (p *page) dropLocateMove() {
	next, cancel := p.scan.tracking.WithoutMove()
	if cancel && p.scan.task.Busy {
		p.scan.task.Stop()
	}
	p.scan.tracking, p.scan.moveFocus = next, navigationFocus{}
}

// A wake belongs to the active window, never to copied page snapshots.
// Only the owner thread touches the scan, including after a timer fires.
type historyScanWake struct {
	page       *page
	generation uint64
	timer      *time.Timer
}

func (a *App) stopHistoryWake() {
	if w := a.historyWake; w != nil {
		w.timer.Stop()
		a.historyWake = nil
	}
}

func (a *App) scheduleHistoryWake(p *page, wait time.Duration) {
	// Restore can replace the query or index without issuing a find command.
	// Check the generation after advanceHistoryScan has reset the scan.
	if w := a.historyWake; w != nil && w.page == p && w.generation == p.scan.task.Seq {
		return
	}
	a.stopHistoryWake()
	post := a.uiPost
	if post == nil {
		post = a.win.Update
	}
	w := &historyScanWake{page: p, generation: p.scan.task.Seq}
	a.historyWake = w
	w.timer = time.AfterFunc(wait, func() {
		post(func() {
			// Stop may race a callback already enqueued on the main thread.
			if a.historyWake != w {
				return
			}
			a.historyWake = nil
			if s := a.current(); s != nil && s.current() == p && p.scan.task.Seq == w.generation {
				a.reconcileHistoryScan()
			}
		})
	})
}

// Mutations, task delivery, the debounce timer and frames all use one
// scheduler. Only the frame caller proceeds to optional background enrichment.
func (a *App) reconcileHistoryScan() (*session, *page) {
	if a.commands.active != nil {
		return nil, nil
	}
	s := a.current()
	if a.closing || a.win == nil && a.uiPost == nil || s == nil || s.repo == nil || s.unavailable.Present() {
		a.stopHistoryWake()
		return nil, nil
	}
	p := s.current()
	if p == nil || p.repo == nil || !(history.ScanPage{Kind: p.Kind(), Primary: p.primaryJob.Busy, Indexed: p.historyIndex != nil, Comparing: p.hasComparisonTable(), Restoring: p.restoreUnfinished()}).Available() {
		a.stopHistoryWake()
		return nil, nil
	}
	if w := a.historyWake; w != nil && w.page != p {
		a.stopHistoryWake()
	}
	if a.advanceHistoryScan(p) {
		return nil, nil
	}
	a.stopHistoryWake()
	return s, p
}

func (a *App) advanceHistoryScan(p *page) bool {
	f := p.timeline.Find()
	v := &p.scan
	resolved := p.resolveLocate(f)
	key := resolved.Key()
	if run, reset := v.tracking.Reconcile(f, key); !run {
		if reset {
			p.resetScan()
		}
		return false
	}
	idx := p.historyIndex
	p.ensureLocateScan(resolved)
	if resolved.DropMove(func() bool { return v.moveFocus != (navigationFocus{}) && v.moveFocus != a.navigationFocus() }) {
		p.dropLocateMove()
	}
	action, wait := v.tracking.Advance(time.Now(), v.task.Busy, v.task.Err)
	switch action {
	case history.Await:
		return true
	case history.DropMove:
		p.dropLocateMove()
		return false
	case history.OpenTarget:
		a.readFindTarget(p, v.tracking.Pending())
		return true
	case history.Idle:
		return false
	case history.Wake:
		a.scheduleHistoryWake(p, wait)
		return true
	case history.ReadMatches:
	default:
		return false
	}
	a.stopHistoryWake()
	repo := p.repo
	// Keep viewport reads bounded. A subsequent jump requests its own body,
	// including when background enrichment is paused or has reached its budget.
	work := resolved.Scan(p.timeline, idx, v.tracking, p.enrich.state)
	v.tracking = v.tracking.WithProgress(work.Progress())
	a.taskRepo(&v.task, repo, "history-find", func(ctx context.Context) (func(), error) {
		result, err := work.Read(ctx, repo)
		return func() {
			if !p.ownsLocateScan(key) {
				return
			}
			if err != nil {
				v.tracking = v.tracking.Failed(err.Error())
				return
			}
			step, focus := v.tracking.Step(), v.moveFocus
			v.tracking, v.moveFocus = v.tracking.Delivered(result), navigationFocus{}
			p.historyFindRevision++
			locate := p.historyLocate()
			switch locate.FollowUp(v.tracking, p.timeline, step, func() bool { return focus == a.navigationFocus() }) {
			case history.AdvanceHit:
				p.applyLocateMove(p.planLocateMove(locate, step), focus)
			case history.PreviewHit:
				v.tracking = v.tracking.PreviewCurrent(p.timeline, historyProjection(p).Index(), p.historyIndex, p.enrich.state)
			}
		}, err
	})
	return true
}

func (p *page) revealFindHit(id string, row int) {
	{
		nextFind := p.timeline.Find()
		nextFind.Current = id
		p.timeline = p.timeline.WithFind(nextFind)
	}
	p.historyFindRevision++
	p.revealHistoryRow(row, ui.Center)
	p.historyFindReveal = p.historyRevealSerial
}

const maxFindPreviews = history.MaxPreviews

// A summary row already in the graph needs just one object, never another
// traversal or a replacement graph. Older snapshots keep their own map.
func (a *App) readFindPreview(p *page, id string) {
	v := &p.scan
	key, repo := v.tracking.Key(), p.repo
	focus := v.moveFocus
	a.taskRepo(&v.task, repo, "history-find-preview", func(ctx context.Context) (func(), error) {
		row, err := history.ReadPreview(ctx, repo, id)
		return func() {
			if !p.ownsLocateScan(key) {
				return
			}
			var clearFailure bool
			v.tracking, clearFailure = v.tracking.ReceivePreview(id, p.timeline.Find().Current, func() bool { return focus == (navigationFocus{}) || focus == a.navigationFocus() }, row, err)
			if clearFailure {
				v.task.ReportError("")
			}
		}, err
	})
}

// Expand only folds that hide this hit. A jump outside the window grows
// the existing range, preserving selection and the installed detail.
func (a *App) readFindTarget(p *page, id string) {
	step := p.scan.tracking.TargetStep(p.timeline, historyProjection(p).Index(), p.historyIndex, p.enrich.state, id)
	if step.Visible {
		if step.Reveal {
			p.revealFindHit(id, step.Row)
		}
		if step.Preview {
			a.readFindPreview(p, id)
		} else {
			p.dropLocateMove()
		}
		return
	}
	v := &p.scan
	idx, repo := p.historyIndex, p.repo
	key := v.tracking.Key()
	original := historyProjectionToken(p)
	focus := a.navigationFocus()
	jump := p.timeline.Jump(id)
	a.taskRepo(&v.task, repo, "history-find-target", func(ctx context.Context) (func(), error) {
		result, full, err := jump.Extend(ctx, repo, idx)
		return func() {
			if !p.ownsLocateScan(key) {
				return
			}
			var action history.JumpResult
			v.tracking, action = v.tracking.ReceiveJump(id, func() bool { return focus == a.navigationFocus() }, func() bool { return original == historyProjectionToken(p) }, err)
			if action == history.ClearJumpError {
				v.task.ReportError("")
			}
			if action != history.ApplyJump {
				return
			}
			p.timeline, p.historyIndex = jump.Applied(p.timeline, result), full
			v.tracking = v.tracking.WithIndex(full)
			positions := historyProjection(p).Index()
			p.timeline = p.timeline.AfterJump(positions, p.CommitID())
			if row, ok := positions.Lookup(id); ok {
				p.historyReadingVersion++
				p.revealFindHit(id, row)
			} else {
				v.tracking = v.tracking.Failed(history.MissingHit)
			}
		}, err
	})
}
