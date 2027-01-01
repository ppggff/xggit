package logs

import (
	"context"
	"fmt"
	"sync"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
	"xggit/internal/logconsole"
)

// CleaningSummary names one step of a cleaning in receipts.
type CleaningSummary struct {
	StoreRun      string `json:"storeRun"`
	Mode          string `json:"mode"`
	Version       uint64 `json:"version"`
	Epoch         uint64 `json:"epoch"`
	Generation    uint64 `json:"generation"`
	Cut           uint64 `json:"cutId"`
	Disk          bool   `json:"disk"`
	MemoryRecords int    `json:"memoryRecords"`
	File          string `json:"file,omitempty"`
	BeforeBytes   int64  `json:"beforeBytes"`
	AfterBytes    int64  `json:"afterBytes"`
	Phase         string `json:"phase"`
	Complete      bool   `json:"complete"`
}

var CleaningFact = cmdkernel.NewFact[CleaningSummary](100, "logMaintenance")

func cleaningTarget(s CleaningSummary) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{CleaningFact.Of(&s)}}
}

type CleanRequest struct {
	Mode            string `json:"mode"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

// CleanResult is the result of diagnostics.clean.
type CleanResult struct {
	StoreRun         string `json:"storeRun"`
	Mode             string `json:"mode"`
	Phase            string `json:"phase"`
	MemoryCleared    bool   `json:"memoryCleared"`
	MemoryRecords    int    `json:"memoryRecords"`
	Files            int    `json:"files"`
	Complete         bool   `json:"complete"`
	Refreshed        bool   `json:"refreshed"`
	SnapshotComplete bool   `json:"snapshotComplete"`
	Records          int    `json:"records"`
}

// cleaning is one command that removes records. A worker prepares the files
// while the writer of the store waits; the change itself happens on the
// goroutine of the application; then the remaining records are read.
type cleaning struct {
	h            Host
	store        *diagnostic.Store
	scope        diagnostic.MaintenanceScope
	metadata     diagnostic.MaintenanceMetadata
	prepared     *handoff
	before       logconsole.State
	task, follow uint64 // generations of the slots
	started      bool
	committed    bool
	settling     *cmdkernel.Guard // what held just before the files changed
	outcome      diagnostic.MaintenanceOutcome
	result       CleanResult
	failed       string
}

// handoff brings the prepared change from the worker. A command that ends
// first lets the writer of the store go on.
type handoff struct {
	mu     sync.Mutex
	closed bool
	lease  *diagnostic.MaintenanceLease
}

func (h *handoff) put(l *diagnostic.MaintenanceLease) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.lease != nil {
		l.Discard()
		return context.Canceled
	}
	h.lease = l
	return nil
}

func (h *handoff) take() *diagnostic.MaintenanceLease {
	h.mu.Lock()
	defer h.mu.Unlock()
	l := h.lease
	h.lease = nil
	return l
}

func (h *handoff) discard() {
	h.mu.Lock()
	h.closed = true
	l := h.lease
	h.lease = nil
	h.mu.Unlock()
	l.Discard()
}

func prepareClean(h Host, args CleanRequest) (feature.Intent[Host], error) {
	l, store := h.Logs(), h.Store()
	if h.Closing() || store == nil {
		return nil, fmt.Errorf("日志存储不可用")
	}
	if err := admit(h, cleanCommand, args.ProjectionToken); err != nil {
		return nil, err
	}
	scope, err := store.CaptureMaintenance(args.Mode)
	if err != nil {
		return nil, err
	}
	v := &cleaning{h: h, store: store, scope: scope, metadata: scope.Metadata(), prepared: &handoff{}, before: l.Console(), task: l.task.Seq + 1, follow: l.follow.Seq}
	v.result = CleanResult{StoreRun: v.metadata.Run, Mode: args.Mode, Phase: "preparing"}
	return v, nil
}

func (v *cleaning) summary(phase string) CleaningSummary {
	m := v.metadata
	return CleaningSummary{StoreRun: m.Run, Mode: m.Mode, Version: m.Version, Epoch: m.Epoch, Generation: m.Generation, Disk: m.Disk, Phase: phase}
}

func (v *cleaning) Start(Host) (feature.Start, error) {
	return feature.Start{Target: cleaningTarget(v.summary("prepared")), Release: func() {
		v.prepared.discard()
		v.scope, v.store, v.outcome = diagnostic.MaintenanceScope{}, nil, diagnostic.MaintenanceOutcome{}
	}}, nil
}

// shown reports whether the console still shows the store that is cleaned.
func (v *cleaning) shown() bool {
	l := v.h.Logs()
	return !v.h.Closing() && v.store != nil && v.h.Store() == v.store && l.State.Session() == v.before.Epoch && l.State.Shown()
}

func (v *cleaning) valid() bool {
	l := v.h.Logs()
	switch {
	case !v.shown():
		return false
	case !v.started:
		return l.Console() == v.before && l.task.Seq+1 == v.task && l.follow.Seq == v.follow && v.scope.Current()
	case l.task.Seq != v.task:
		return false
	case v.committed:
		return v.scope.CurrentAfter(v.outcome)
	}
	return v.scope.Current()
}

func (v *cleaning) TaskGuard(generation uint64) cmdkernel.Guard {
	if v.settling != nil {
		return *v.settling
	}
	if !v.started || !v.valid() || generation != v.task {
		return feature.Gone()
	}
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "log-maintenance:" + v.metadata.Run, Generation: generation}, {Lane: "log-console", Generation: v.before.Epoch}}}
}

var cleanStages = feature.Publishes("log.file.removed", "log.file.rewritten", "log.memory.cleared", "log.snapshot.loaded", "log.snapshot.partial").Reads()

func (v *cleaning) Apply(h Host, e *cmdexec.Execution) error {
	if err := cleanStages.BeforeWrite(e); err != nil {
		return err
	}
	if v.started || !v.valid() {
		return fmt.Errorf("缺少有效的正式日志清理合同")
	}
	l := h.Logs()
	v.started = true
	h.CommandWork().Answer(e).Report(v.result)
	l.follow.Stop()
	scope, prepared, work := v.scope, v.prepared, h.CommandWork().Worker(e, &l.task)
	work(feature.Work{Name: "prepare-log-maintenance", Do: func(ctx context.Context) (func(feature.Answer), error) {
		lease, err := scope.Prepare(ctx)
		if err == nil {
			err = prepared.put(lease)
		}
		return func(answer feature.Answer) { v.commit(answer, work, err) }, err
	}})
	return nil
}

func (v *cleaning) problem() string {
	if v.metadata.Mode == "all" {
		return "clear-failed"
	}
	return "cleanup-failed"
}

func (v *cleaning) fail(answer feature.Answer, err error) {
	if v.shown() {
		v.h.Logs().content.failure = v.problem()
	}
	v.result.Phase = "failed"
	answer.Report(v.result)
	v.failed = err.Error()
	answer.FailContent("log_maintenance_failed", v.failed)
}

func (v *cleaning) commit(answer feature.Answer, work func(feature.Work), prepareErr error) {
	if !answer.Live() || !v.valid() {
		return
	}
	if prepareErr != nil {
		v.fail(answer, prepareErr)
		return
	}
	lease := v.prepared.take()
	if lease == nil {
		v.fail(answer, fmt.Errorf("日志清理准备租约已释放"))
		return
	}
	defer lease.Discard()
	// The receipt is judged by what held before the change. The change itself
	// moves the store on, and so may its policy right after.
	live := v.TaskGuard(v.task)
	outcome, err := lease.Commit()
	if outcome.Run == "" {
		v.fail(answer, err)
		return
	}
	v.committed, v.outcome = true, outcome
	v.result.Phase, v.result.MemoryCleared, v.result.MemoryRecords, v.result.Files, v.result.Complete = "committed", outcome.MemoryCleared, outcome.MemoryRecords, len(outcome.Files), outcome.Complete
	install := func() {
		answer.Report(v.result)
		if v.shown() {
			v.h.Logs().cleaned(outcome.MemoryCleared)
		}
	}
	if effects := v.effects(); len(effects) > 0 {
		v.settling = &live
		failure := answer.Commit(effects, install)
		v.settling = nil
		if failure != nil {
			return
		}
	} else {
		// Nothing was removed, so there is nothing to record.
		install()
	}
	if err != nil {
		v.fail(answer, err)
	}
	if !v.valid() {
		answer.Cancel("log_target_changed", "原日志存储已变化")
		return
	}
	v.result.Phase = "reading"
	answer.Report(v.result)
	l, store := v.h.Logs(), v.store
	v.task = l.task.Seq + 1
	// Without a name the reading leaves no record in the store it has cleared.
	work(feature.Work{Do: func(ctx context.Context) (func(feature.Answer), error) {
		found, err := read(ctx, store)
		return func(answer feature.Answer) { v.publish(answer, found, err) }, err
	}})
}

// effects lists what was really removed.
func (v *cleaning) effects() []cmdkernel.Effect {
	before, after := v.summary("prepared"), v.summary("committed")
	o := v.outcome
	after.Version, after.Epoch, after.Cut, after.MemoryRecords, after.Complete = o.Version, o.Epoch, o.Cut, o.MemoryRecords, o.Complete
	effects := []cmdkernel.Effect{}
	if o.MemoryCleared {
		effects = append(effects, cmdkernel.Effect{Kind: "log.memory.cleared", Before: cleaningTarget(before), After: cleaningTarget(after)})
	}
	for _, f := range o.Files {
		b, n := before, after
		b.File, b.BeforeBytes, b.AfterBytes = f.Name, f.BeforeBytes, f.BeforeBytes
		n.File, n.BeforeBytes, n.AfterBytes = f.Name, f.BeforeBytes, f.AfterBytes
		effects = append(effects, cmdkernel.Effect{Kind: "log.file." + f.Kind, Before: cleaningTarget(b), After: cleaningTarget(n)})
	}
	return effects
}

// cleaned drops what was read from the store. Clearing also ends the
// conditions and the record that named records of it.
func (l *Engine) cleaned(cleared bool) {
	c := l.content
	c.live, c.archive, c.entries = liveCache{}, nil, nil
	c.dirty, c.complete = true, false
	c.version++
	l.content, l.archived = c, archiveFilter{}
	if cleared {
		l.State = l.State.withoutRecords()
		l.record = record{}
	}
}

func (v *cleaning) publish(answer feature.Answer, found Snapshot, readErr error) {
	if !answer.Live() || !v.valid() {
		return
	}
	l := v.h.Logs()
	if err := l.publish(answer, found, readErr, func() {
		if !v.outcome.Complete {
			l.content.failure = v.problem()
		}
		v.result.Phase, v.result.Refreshed, v.result.SnapshotComplete, v.result.Records = "settled", true, readErr == nil, len(found.live.entries)
		answer.Report(v.result)
	}); err != nil || readErr == nil {
		return
	}
	if v.failed != "" {
		answer.FailContent("log_maintenance_failed", v.failed) // the first failure stays
		return
	}
	answer.FailContent("log_read_failed", readErr.Error())
}
