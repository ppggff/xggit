package app

import (
	"context"
	"fmt"
	"sync"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/logconsole"
)

type logMaintenanceSummary struct {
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

var logMaintenanceFact = cmdkernel.NewFact[logMaintenanceSummary](100, "logMaintenance")

// Preparation lends only a captured domain capability to a worker. The model
// owner commits its disposable lease and publishes each actual effect before
// starting the required, same-execution read of surviving records.
type diagnosticMaintenanceIntent struct {
	store                      *diagnostic.Store
	scope                      diagnostic.MaintenanceScope
	metadata                   diagnostic.MaintenanceMetadata
	handoff                    *diagnosticMaintenanceHandoff
	before                     logconsole.State
	generation, liveGeneration uint64
	installed, committed       bool
	outcome                    diagnostic.MaintenanceOutcome
	result                     diagnosticMaintenanceResult
}

// Scalars only: cached results cannot expose a live lease, Store or file list.
type diagnosticMaintenanceResult struct {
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

// A terminal execution must release the paused writer even when its queued
// callback is discarded. This handoff owns only this command's prepared lease.
type diagnosticMaintenanceHandoff struct {
	mu     sync.Mutex
	closed bool
	lease  *diagnostic.MaintenanceLease
}

func (h *diagnosticMaintenanceHandoff) put(l *diagnostic.MaintenanceLease) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.lease != nil {
		l.Discard()
		return context.Canceled
	}
	h.lease = l
	return nil
}
func (h *diagnosticMaintenanceHandoff) take() *diagnostic.MaintenanceLease {
	h.mu.Lock()
	defer h.mu.Unlock()
	l := h.lease
	h.lease = nil
	return l
}
func (h *diagnosticMaintenanceHandoff) discard() {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.closed = true
	l := h.lease
	h.lease = nil
	h.mu.Unlock()
	l.Discard()
}

func (a *App) resolveDiagnosticMaintenance(args cmdexec.Args) (*auxiliaryIntent, error) {
	if a.closing || diagnostic.Default == nil {
		return nil, fmt.Errorf("日志存储不可用")
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	if reason := a.diagnosticCommandDisabled("diagnostics.clean"); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.diagnosticConsoleToken() {
		return nil, fmt.Errorf("日志控制台状态已变化，请重新查询")
	}
	scope, err := diagnostic.Default.CaptureMaintenance(args.Mode)
	if err != nil {
		return nil, err
	}
	v := &diagnosticMaintenanceIntent{store: diagnostic.Default, scope: scope, metadata: scope.Metadata(), handoff: &diagnosticMaintenanceHandoff{}, before: a.diagnosticConsoleState(), generation: a.diagnostic.job.Seq + 1, liveGeneration: a.diagnostic.liveJob.Seq}
	v.result = diagnosticMaintenanceResult{StoreRun: v.metadata.Run, Mode: args.Mode, Phase: "preparing"}
	fact := v.fact("prepared")
	return &auxiliaryIntent{logMaintenance: v, before: cmdkernel.Target{Facts: cmdkernel.Facts{logMaintenanceFact.Of(&fact)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{logMaintenanceFact.Of(&fact)}}}, nil
}

func (v *diagnosticMaintenanceIntent) fact(phase string) logMaintenanceSummary {
	return logMaintenanceSummary{StoreRun: v.metadata.Run, Mode: v.metadata.Mode, Version: v.metadata.Version, Epoch: v.metadata.Epoch, Generation: v.metadata.Generation, Disk: v.metadata.Disk, Phase: phase}
}
func (a *App) diagnosticMaintenanceSceneCurrent(v *diagnosticMaintenanceIntent) bool {
	return v != nil && !a.closing && v.store != nil && diagnostic.Default == v.store && a.diagnostic.consoleEpoch == v.before.Epoch && (a.diagnostic.open || a.diagnostic.detailOpen)
}
func (a *App) diagnosticMaintenanceValid(v *diagnosticMaintenanceIntent) bool {
	if !a.diagnosticMaintenanceSceneCurrent(v) {
		return false
	}
	if !v.installed {
		return a.diagnosticConsoleState() == v.before && a.diagnostic.job.Seq+1 == v.generation && a.diagnostic.liveJob.Seq == v.liveGeneration && v.scope.Current()
	}
	if a.diagnostic.job.Seq != v.generation {
		return false
	}
	if v.committed {
		return v.scope.CurrentAfter(v.outcome)
	}
	return v.scope.Current()
}
func (a *App) diagnosticMaintenanceTaskGuard(v *diagnosticMaintenanceIntent, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	if !a.diagnosticMaintenanceValid(v) || !v.installed || j != &a.diagnostic.job || generation != v.generation {
		return invalidLifecycleGuard()
	}
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "log-maintenance:" + v.metadata.Run, Generation: generation}, {Lane: "log-console", Generation: v.before.Epoch}}}
}

func (a *App) applyDiagnosticMaintenance(e *cmdexec.Execution, v *diagnosticMaintenanceIntent) error {
	if e == nil || e.Kernel == nil || !e.Kernel.Running() || e.Result.CommandID != "diagnostics.clean" || v == nil || v.installed || v.handoff == nil || !a.diagnosticMaintenanceValid(v) {
		return fmt.Errorf("缺少有效的正式日志清理合同")
	}
	v.installed = true
	e.Result.Data = v.result
	a.diagnostic.liveJob.Stop()
	scope, handoff := v.scope, v.handoff
	a.fileTask(&a.diagnostic.job, "prepare-log-maintenance", func(ctx context.Context) (func(), error) {
		lease, err := scope.Prepare(ctx)
		if err == nil {
			err = handoff.put(lease)
		}
		return func() { a.commitDiagnosticMaintenance(e, v, err) }, err
	})
	return nil
}

func (a *App) failDiagnosticMaintenance(e *cmdexec.Execution, v *diagnosticMaintenanceIntent, err error) {
	if a.diagnosticMaintenanceSceneCurrent(v) {
		a.diagnostic.failure = "cleanup-failed"
		if v.metadata.Mode == "all" {
			a.diagnostic.failure = "clear-failed"
		}
	}
	v.result.Phase = "failed"
	e.Result.Data = v.result
	e.Fail("log_maintenance_failed", err.Error())
	a.commandContentFailure(err)
}

func (a *App) commitDiagnosticMaintenance(e *cmdexec.Execution, v *diagnosticMaintenanceIntent, prepareErr error) {
	task := a.commands.activeTask
	if e == nil || !e.Kernel.CheckContext() || task == nil || task.Execution != e || task.Slot != &a.diagnostic.job || !a.diagnosticMaintenanceValid(v) {
		return
	}
	if prepareErr != nil {
		a.failDiagnosticMaintenance(e, v, prepareErr)
		return
	}
	lease := v.handoff.take()
	if lease == nil {
		a.failDiagnosticMaintenance(e, v, fmt.Errorf("日志清理准备租约已释放"))
		return
	}
	defer lease.Discard()
	live := a.diagnosticMaintenanceTaskGuard(v, task.Slot, task.Generation)
	outcome, err := lease.Commit()
	if outcome.Run == "" {
		a.failDiagnosticMaintenance(e, v, err)
		return
	}
	v.committed, v.outcome = true, outcome
	v.result.Phase, v.result.MemoryCleared, v.result.MemoryRecords, v.result.Files, v.result.Complete = "committed", outcome.MemoryCleared, outcome.MemoryRecords, len(outcome.Files), outcome.Complete
	effects := []cmdkernel.Effect{}
	before, after := v.fact("prepared"), v.fact("committed")
	after.Version, after.Epoch, after.Cut, after.MemoryRecords, after.Complete = outcome.Version, outcome.Epoch, outcome.Cut, outcome.MemoryRecords, outcome.Complete
	if outcome.MemoryCleared {
		effects = append(effects, cmdkernel.Effect{Kind: "log.memory.cleared", Before: cmdkernel.Target{Facts: cmdkernel.Facts{logMaintenanceFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{logMaintenanceFact.Of(&after)}}})
	}
	for _, f := range outcome.Files {
		b, n := before, after
		b.File, b.BeforeBytes, b.AfterBytes = f.Name, f.BeforeBytes, f.BeforeBytes
		n.File, n.BeforeBytes, n.AfterBytes = f.Name, f.BeforeBytes, f.AfterBytes
		effects = append(effects, cmdkernel.Effect{Kind: "log.file." + f.Kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{logMaintenanceFact.Of(&b)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{logMaintenanceFact.Of(&n)}}})
	}
	// This is the guard validated immediately before the serialized metadata
	// operations. Their facts survive our own epoch/version change and later
	// external policy changes; only the subsequent view read needs a new fence.
	swap := func() cmdkernel.StateToken {
		e.Result.Data = v.result
		if a.diagnosticMaintenanceSceneCurrent(v) {
			a.installDiagnosticMaintenance(outcome)
		}
		return a.uiStateToken()
	}
	if len(effects) > 0 {
		if failure := task.Kernel.Commit(live, effects, swap); failure != nil {
			a.commandContentFailure(failure)
			return
		}
	} else {
		// A successful no-op has no fabricated business receipt. The following
		// read still publishes its own actual snapshot under this execution.
		swap()
	}
	if err != nil {
		a.failDiagnosticMaintenance(e, v, err)
	}
	if !a.diagnosticMaintenanceValid(v) {
		e.Kernel.Cancel("log_target_changed", "原日志存储已变化")
		return
	}
	v.result.Phase = "reading"
	e.Result.Data = v.result
	store := v.store
	v.generation = a.diagnostic.job.Seq + 1
	// An empty trace name prevents clear-all from immediately adding a new log.
	a.fileTask(&a.diagnostic.job, "", func(ctx context.Context) (func(), error) {
		snapshot, readErr := readDiagnosticSnapshot(ctx, store)
		return func() { a.publishDiagnosticMaintenanceRead(e, v, snapshot, readErr) }, readErr
	})
}

func (a *App) installDiagnosticMaintenance(outcome diagnostic.MaintenanceOutcome) {
	d := &a.diagnostic
	d.liveCache, d.archiveFilter = diagnosticLiveCache{}, diagnosticArchiveFilter{}
	d.archived, d.entries = nil, nil
	d.archiveDirty, d.snapshotComplete = true, false
	d.snapshotEpoch++
	if outcome.MemoryCleared {
		d.repository, d.operation, d.actionID, d.taskRun, d.taskID = "", "", "", "", 0
		d.detailOpen, d.detailLoaded = false, false
		d.detailEpoch++
		d.detail = diagnostic.Entry{}
		d.detailTexts, d.detailReading, d.detailNotes = nil, nil, nil
	}
}

func (a *App) publishDiagnosticMaintenanceRead(e *cmdexec.Execution, v *diagnosticMaintenanceIntent, snapshot diagnosticReadSnapshot, readErr error) {
	task := a.commands.activeTask
	if e == nil || !e.Kernel.CheckContext() || task == nil || task.Execution != e || task.Slot != &a.diagnostic.job || !a.diagnosticMaintenanceValid(v) {
		return
	}
	before := a.diagnosticSnapshotFact("reading")
	after := logSnapshotSummary{StoreRun: v.metadata.Run, Version: before.Version + 1, Records: len(snapshot.cache.entries), Complete: readErr == nil, Captured: snapshot.captured.Format(time.RFC3339Nano), Phase: "loaded"}
	kind := "log.snapshot.loaded"
	if readErr != nil {
		after.Phase, kind = "partial", "log.snapshot.partial"
	}
	if err := task.Kernel.Commit(a.diagnosticMaintenanceTaskGuard(v, task.Slot, task.Generation), []cmdkernel.Effect{{Kind: kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{logSnapshotFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{logSnapshotFact.Of(&after)}}}}, func() cmdkernel.StateToken {
		a.installDiagnosticReadSnapshot(snapshot, v.metadata.Run, readErr == nil)
		if !v.outcome.Complete {
			a.diagnostic.failure = "cleanup-failed"
			if v.metadata.Mode == "all" {
				a.diagnostic.failure = "clear-failed"
			}
		}
		v.result.Phase, v.result.Refreshed, v.result.SnapshotComplete, v.result.Records = "settled", true, readErr == nil, len(snapshot.cache.entries)
		e.Result.Data = v.result
		return a.uiStateToken()
	}); err != nil {
		a.commandContentFailure(err)
		return
	}
	if readErr != nil {
		if e.Kernel.Result.Error == nil {
			e.Fail("log_read_failed", readErr.Error())
		}
		a.commandContentFailure(readErr)
	}
}
