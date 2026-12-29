package app

// Cross-feature coordination. The page owns the task slot and the window schedules wakeups.
// The repository pause applies to all its open pages.

import (
	"context"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

type historyEnrichment struct {
	task  cmdexec.Slot
	state history.Enrichment
}

func (p *page) historyBackgroundGeneration() uint64 { return p.enrich.state.Generation(p.historyIndex) }

func (s *session) historySuspension() (pause history.Suspension) {
	if s != nil {
		return s.suspension
	}
	return
}
func (p *page) backgroundPlan(s *session, args history.Plan) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	b := &p.enrich
	before, after, err = b.state.PrepareControl(args, s != nil, s.historySuspension(), p.historyIndex, p.historyFilter().Reading, time.Now(), english.Text(nil))
	if err != nil {
		return
	}
	swap = func() {
		var stop bool
		b.state, s.suspension, stop = b.state.Control(args.Mode, s.suspension)
		if stop {
			for _, other := range s.pages.All() {
				other.enrich.task.Stop()
				other.enrich.state = other.enrich.state.Interrupted()
			}
		}
	}
	return
}
func (a *App) backgroundRequest(s *session, p *page, mode string) UICommandRequest {
	return UICommandRequest{Version: UICommandSchema, ID: "history.background", Source: "button", Arguments: cmdexec.EncodeArgs(p.enrich.state.Input(a.repositoryCommandKey(s), p.ID(), mode))}
}
func (p *page) stopHistoryWorkers() { p.enrich.task.Stop(); p.scan.task.Stop() }
func (a *App) advanceHistoryWorkers(c *ui.Context) {
	s, p := a.reconcileHistoryScan()
	if p == nil {
		return
	}
	b, idx := &p.enrich, p.historyIndex
	switch b.state.CheckWindow(idx) {
	case history.NoHistory:
		return
	case history.ReplaceWorker:
		b.task.Stop()
		p.historyFindCache = historyFindCache{}
		b.task.Reset()
		b.state = b.state.Starting(idx, p.timeline)
	}
	plan := history.WorkerTask{Completed: b.task.Completed, Busy: b.task.Busy, Error: b.task.Err, Detail: p.detailJob.Busy, Metadata: p.metadataJob.Busy}
	next, wait, read, clearFailure := b.state.Schedule(plan, s.suspension, time.Now)
	b.state = next
	if clearFailure {
		b.task.ReportError("")
	}
	if wait > 0 {
		c.After(wait)
	}
	if !read {
		return
	}
	batch := b.state.Batch()
	a.taskRepo(&b.task, p.repo, "history-enrich", func(ctx context.Context) (func(), error) {
		rows, more, err := batch.Read(ctx)
		return func() {
			next, outcome := b.state.Deliver(idx, p.historyIndex, s.suspension, rows, more, err, time.Now)
			if !outcome.Accepted {
				return
			}
			b.state = next
			if outcome.ClearError {
				b.task.ReportError("")
			}
			if outcome.InvalidateFind {
				p.historyFindCache = historyFindCache{}
			}
		}, err
	})
}
func (p *page) fullHistoryRow(co gitread.Commit) gitread.Commit {
	return p.enrich.state.Full(p.historyIndex, co)
}

type backgroundInput = history.BackgroundInput

func (p *page) backgroundStatus(s *session, now time.Time, locale ...string) (string, string, string) {
	return p.enrich.state.Snapshot(s != nil, s.historySuspension()).Status(now, english.Text(locale))
}

func (s *session) releaseBranchWindows() {
	if s.branchWindows != nil {
		s.branchWindows.Close()
		s.branchWindows = nil
	}
}
