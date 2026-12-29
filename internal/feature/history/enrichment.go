package history

import (
	"context"
	"errors"
	"strconv"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"

	"xggit/internal/gitread"
)

// Suspension is shared by the open pages of a single repository. It is
// independent of the visibility of any particular progress indicator.
type Suspension struct{ paused bool }

func Suspended(v bool) Suspension { return Suspension{v} }
func (v Suspension) Paused() bool { return v.paused }

// Enrichment belongs to one installed index. It is never part of a visit
// or saved page. Successful blocks can be shared by several table frames.
type Enrichment struct {
	index  *gitread.HistoryIndex
	view   Background
	blocks Messages
	hidden bool
}

func Enrich(index *gitread.HistoryIndex, view Background, blocks Messages) Enrichment {
	view.Current, view.Paused = false, false
	return Enrichment{index: index, view: view, blocks: blocks}
}
func (e Enrichment) Progress() Background                     { return e.view }
func (e Enrichment) Hidden() bool                             { return e.hidden }
func (e Enrichment) Blocks() Messages                         { return e.blocks }
func (e Enrichment) Current(index *gitread.HistoryIndex) bool { return e.index == index }
func (e Enrichment) Generation(index *gitread.HistoryIndex) uint64 {
	if !e.Current(index) {
		return e.view.Generation + 1
	}
	return e.view.Generation
}
func (e Enrichment) Starting(index *gitread.HistoryIndex, s State) Enrichment {
	return Enrich(index, Background{Generation: e.Generation(index), Total: index.Len(), Complete: s.CompleteMessages(index.Len())}, Messages{})
}
func (e Enrichment) Snapshot(current bool, pause Suspension) Background {
	v := e.view
	v.Current, v.Paused = current, current && pause.paused
	return v
}
func (e Enrichment) Failed(err error, now time.Time) Enrichment {
	b := &e.view
	b.Generation++
	b.Failure = err.Error()
	if retry, ok := Retry(err, b.Attempt, now); ok {
		b.Retry = retry
		b.Attempt++
	} else {
		e.hidden = false
	}
	return e
}

// Control changes this progress panel. On pause the host also retires every
// page's active task, including this one, by installing Interrupted.
func (e Enrichment) Control(mode string, current Suspension) (Enrichment, Suspension, bool) {
	e.view.Generation++
	e.hidden = mode == "hide"
	if e.hidden {
		return e, current, false
	}
	e.view.Failure = ""
	e.view.Retry = time.Time{}
	e.view.Attempt = 0
	pause := mode == "pause"
	return e, Suspended(pause), pause
}
func (e Enrichment) Interrupted() Enrichment {
	e.view.Retry = time.Time{}
	e.view.Generation++
	return e
}

// Advance never starts work. The host owns timers and task slots. A read
// may start only after an outstanding timeout has been consumed.
func (e Enrichment) Advance(now time.Time, pause Suspension, busy bool) (Enrichment, time.Duration, bool) {
	b := &e.view
	if b.Complete || busy {
		return e, 0, false
	}
	if b.Started.IsZero() {
		b.Started = now
	}
	if pause.paused {
		return e, 0, false
	}
	if !b.Retry.IsZero() {
		if left := b.Retry.Sub(now); left > 0 {
			return e, min(time.Second, left), false
		}
		b.Retry = time.Time{}
		b.Failure = ""
		b.Generation++
	}
	return e, 0, b.Failure == ""
}

type Batch struct {
	index *gitread.HistoryIndex
	start int
}

func (e Enrichment) Batch() Batch { return Batch{e.index, e.view.Done} }
func (b Batch) Read(ctx context.Context) ([]gitread.Commit, bool, error) {
	return b.index.Read(ctx, b.start, 512)
}
func (e Enrichment) Extended(rows []gitread.Commit, more bool) Enrichment {
	e.blocks = e.blocks.Extended(rows)
	e.view.Done += len(rows)
	e.view.Attempt = 0
	e.view.Complete = !more
	return e
}
func (e Enrichment) Full(index *gitread.HistoryIndex, c gitread.Commit) gitread.Commit {
	if c.SummaryOnly && e.Current(index) {
		return e.blocks.Full(c)
	}
	return c
}

type BackgroundInput struct {
	cmdexec.Empty
	Generation string `json:"generation,omitempty"`
	Mode       string `json:"mode,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}

func (e Enrichment) Input(repo, page, mode string) BackgroundInput {
	return BackgroundInput{Repository: repo, Page: page, Mode: mode, Generation: strconv.FormatUint(e.view.Generation, 10)}
}

func (e Enrichment) PrepareControl(args Plan, active bool, pause Suspension, index *gitread.HistoryIndex, reading bool, now time.Time, text func(string) string) (feature.PresentationSummary, feature.PresentationSummary, error) {
	if reading {
		return feature.PresentationSummary{}, feature.PresentationSummary{}, ReadNotReady()
	}
	v := e.Snapshot(active, pause)
	v.Current = v.Current && e.Current(index)
	return v.Change(BackgroundRequest{Mode: args.Mode, Generation: args.Generation}, now, text)
}

type WorkerState uint8

const (
	NoHistory WorkerState = iota
	ReplaceWorker
	UseWorker
)

func (e Enrichment) CheckWindow(index *gitread.HistoryIndex) WorkerState {
	if !index.TotalKnown() || index.Len() == 0 {
		return NoHistory
	}
	if !e.Current(index) {
		return ReplaceWorker
	}
	return UseWorker
}

type WorkerTask struct {
	Completed, Busy, Detail, Metadata bool
	Error                             string
}

// A task-level failure can arrive without a row callback. Incorporate it
// before checking retries. The clock is sampled again after a failure.
func (e Enrichment) Schedule(task WorkerTask, pause Suspension, now func() time.Time) (next Enrichment, wait time.Duration, read, clear bool) {
	if !task.Completed && task.Error != "" && e.view.Failure == "" && !task.Busy {
		e = e.Failed(errors.New(task.Error), now())
		clear = true
	}
	next, wait, read = e.Advance(now(), pause, task.Busy)
	return next, wait, read && !task.Detail && !task.Metadata, clear
}

func (e Enrichment) AcceptsBatch(original, current *gitread.HistoryIndex, pause Suspension) bool {
	return original == current && e.Current(original) && !pause.Paused()
}
func (e Enrichment) AddRows(rows []gitread.Commit, more bool) (Enrichment, bool) {
	before := e.blocks.Len()
	next := e.Extended(rows, more)
	return next, next.blocks.Len() != before
}

// BatchOutcome separates a stale delivery from a failed current read.
// Failure belongs to the retry state. The task's error is then consumed
// once, and only the arrival of new blocks invalidates cached hits.
type BatchOutcome struct {
	Accepted, ClearError, InvalidateFind bool
}

func (e Enrichment) Deliver(original, current *gitread.HistoryIndex, pause Suspension, rows []gitread.Commit, more bool, err error, now func() time.Time) (Enrichment, BatchOutcome) {
	if !e.AcceptsBatch(original, current, pause) {
		return e, BatchOutcome{}
	}
	if err != nil {
		return e.Failed(err, now()), BatchOutcome{Accepted: true, ClearError: true}
	}
	next, changed := e.AddRows(rows, more)
	return next, BatchOutcome{Accepted: true, InvalidateFind: changed}
}
