package app

// Cross-feature coordination. The page owns the task slot and the window schedules wakeups.
// The repository pause applies to all its open pages.

import (
	"context"
	"errors"
	"strconv"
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

func (p *page) historyBackgroundGeneration() uint64          { return p.enrich.state.Generation(p.historyIndex) }
func (b *historyEnrichment) failed(err error, now time.Time) { b.state = b.state.Failed(err, now) }
func (b *historyEnrichment) snapshot(s *session) history.Background {
	if s == nil {
		return b.state.Snapshot(false, history.Suspension{})
	}
	return b.state.Snapshot(true, s.suspension)
}
func (b *historyEnrichment) status(s *session, now time.Time, locale ...string) (string, string, string) {
	return b.snapshot(s).Status(now, localeText(locale))
}
func (p *page) backgroundPlan(s *session, args history.Plan) (before, after feature.PresentationSummary, swap func(), stored *prefs, err error) {
	if p.historyFilter().reading {
		err = historyReadNotReady()
		return
	}
	b := &p.enrich
	view := b.snapshot(s)
	view.Current = view.Current && b.state.Current(p.historyIndex)
	before, after, err = view.Change(history.BackgroundRequest{Mode: args.Mode, Generation: args.Generation}, time.Now(), localeText(nil))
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
	return UICommandRequest{Version: UICommandSchema, ID: "history.background", Source: "button", Arguments: cmdexec.EncodeArgs(backgroundInput{Repository: a.repositoryCommandKey(s), Page: p.ID(), Mode: mode, Generation: strconv.FormatUint(p.enrich.state.Progress().Generation, 10)})}
}
func (p *page) stopHistoryWorkers() { p.enrich.task.Stop(); p.scan.task.Stop() }
func (a *App) advanceHistoryWorkers(c *ui.Context) {
	s, p := a.reconcileHistoryScan()
	if p == nil {
		return
	}
	b, idx := &p.enrich, p.historyIndex
	if !idx.TotalKnown() || idx.Len() == 0 {
		return
	}
	if !b.state.Current(idx) {
		b.task.Stop()
		p.historyFindCache = historyFindCache{}
		b.task.Reset()
		b.state = b.state.Starting(idx, p.timeline)
	}
	if !b.task.Completed && b.task.Err != "" && b.state.Progress().Failure == "" && !b.task.Busy {
		b.failed(errors.New(b.task.Err), time.Now())
		b.task.ReportError("")
	}
	next, wait, read := b.state.Advance(time.Now(), s.suspension, b.task.Busy)
	b.state = next
	if wait > 0 {
		c.After(wait)
	}
	if !read || p.detailJob.Busy || p.metadataJob.Busy {
		return
	}
	batch := b.state.Batch()
	a.taskRepo(&b.task, p.repo, "history-enrich", func(ctx context.Context) (func(), error) {
		rows, more, err := batch.Read(ctx)
		return func() {
			if p.historyIndex != idx || !b.state.Current(idx) || s.suspension.Paused() {
				return
			}
			if err != nil {
				b.failed(err, time.Now())
				b.task.ReportError("")
				return
			}
			before := b.state.Blocks().Len()
			b.state = b.state.Extended(rows, more)
			if b.state.Blocks().Len() != before {
				p.historyFindCache = historyFindCache{}
			}
		}, err
	})
}
func (p *page) fullHistoryRow(co gitread.Commit) gitread.Commit {
	return p.enrich.state.Full(p.historyIndex, co)
}

type backgroundInput struct {
	cmdexec.Empty
	Generation string `json:"generation,omitempty"`
	Mode       string `json:"mode,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}

func (p *page) backgroundStatus(s *session, now time.Time, locale ...string) (string, string, string) {
	return p.enrich.status(s, now, locale...)
}

func (s *session) releaseBranchWindows() {
	if s.branchWindows != nil {
		s.branchWindows.Close()
		s.branchWindows = nil
	}
}
