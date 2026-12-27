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

func (p *page) scanMatches(key string) bool { return p.scan.tracking.Matches(p.historyIndex, key) }
func (p *page) ownsLocateScan(key string) bool {
	f := p.timeline.Find()
	return p.scan.tracking.Owns(p.historyIndex, key, p.resolveLocate(f).key, f.Enabled)
}
func (p *page) invalidateLocateIndex() {
	f := p.timeline.Find()
	if !p.scan.tracking.Stopped() || !p.scan.tracking.KeepCancellation(f.Enabled, p.resolveLocate(f).key) {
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
	if p.scanMatches(q.key) {
		return
	}
	p.resetScan()
	p.scan.tracking = history.Track(q.key, p.historyIndex, p.cachedHistoryHighlights(q.key, q.terms)["subject"], time.Now())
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
	if p == nil || !hasHistory(p) || p.repo == nil || p.primaryJob.Busy || p.historyIndex == nil || p.hasComparisonTable() || p.restoreUnfinished() {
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
	terms, key := resolved.terms, resolved.key
	if run, reset := v.tracking.Reconcile(f, key); !run {
		if reset {
			p.resetScan()
		}
		return false
	}
	idx := p.historyIndex
	p.ensureLocateScan(resolved)
	if resolved.draftErr != nil || v.moveFocus != (navigationFocus{}) && v.moveFocus != a.navigationFocus() {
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
	work := p.timeline.Scan(idx, terms, p.findPreviewCandidates())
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
			if locate.checkAction("step") != nil {
				return
			}
			if step != "" && focus == a.navigationFocus() {
				p.applyLocateMove(p.planLocateMove(locate, step), focus)
				return
			}
			if v.tracking.CheckCurrent(p.timeline) {
				v.tracking = v.tracking.PreviewCurrent(p.timeline, historyProjection(p).index, p.historyIndex, p.enrich.state)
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

func (p *page) needsFindPreview(row int) bool {
	return p.scan.tracking.NeedsPreview(p.timeline, p.enrich.state, p.historyIndex, row)
}
func (p *page) findPreviewCandidates() map[string]struct{} {
	return p.scan.tracking.Candidates(p.timeline, p.enrich.state, p.historyIndex)
}

// A summary row already in the graph needs just one object, never another
// traversal or a replacement graph. Older snapshots keep their own map.
func (a *App) readFindPreview(p *page, id string) {
	v := &p.scan
	key, repo := v.tracking.Key(), p.repo
	focus := v.moveFocus
	a.taskRepo(&v.task, repo, "history-find-preview", func(ctx context.Context) (func(), error) {
		row, err := history.ReadPreview(ctx, repo, id)
		return func() {
			if !p.ownsLocateScan(key) || !v.tracking.CanPreview(id, p.timeline.Find().Current) {
				return
			}
			v.tracking = v.tracking.WithTarget("")
			if focus != (navigationFocus{}) && focus != a.navigationFocus() {
				v.task.ReportError("")
				return
			}
			if err != nil {
				v.tracking = v.tracking.Failed(err.Error())
				return
			}
			v.tracking = v.tracking.WithPreview(row)
		}, err
	})
}

// Expand only folds that hide this hit. A jump outside the window grows
// the existing range, preserving selection and the installed detail.
func (a *App) readFindTarget(p *page, id string) {
	if row, visible := historyProjection(p).index.Lookup(id); visible {
		if p.timeline.Find().Current != id {
			p.revealFindHit(id, row)
		}
		if p.needsFindPreview(row) {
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
			if !p.ownsLocateScan(key) || v.tracking.Pending() != id {
				return
			}
			if focus != a.navigationFocus() {
				v.tracking = v.tracking.WithTarget("")
				v.task.ReportError("")
				return
			}
			if original != historyProjectionToken(p) {
				v.tracking = v.tracking.WithTarget("")
				v.tracking = v.tracking.Failed(history.StaleProjection)
				return
			}
			v.tracking = v.tracking.WithTarget("")
			if err != nil {
				v.tracking = v.tracking.Failed(err.Error())
				return
			}
			p.timeline, p.historyIndex = jump.Applied(p.timeline, result), full
			v.tracking = v.tracking.WithIndex(full)
			positions := historyProjection(p).index
			p.timeline = p.timeline.WithRow(-1)
			if i, ok := positions.Lookup(p.commit.OID); ok {
				p.timeline = p.timeline.WithRow(i)
				p.timeline = p.timeline.WithHiddenCursor("")
			}
			if row, ok := positions.Lookup(id); ok {
				p.historyReadingVersion++
				p.revealFindHit(id, row)
			} else {
				v.tracking = v.tracking.Failed(history.MissingHit)
			}
		}, err
	})
}
