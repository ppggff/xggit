package app

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
	"xggit/internal/logconsole"
	"xggit/internal/operation"
)

type logSnapshotSummary struct {
	StoreRun string `json:"storeRun"`
	Version  uint64 `json:"version"`
	Records  int    `json:"records"`
	Complete bool   `json:"complete"`
	Captured string `json:"captured"`
	Phase    string `json:"phase"`
}

var logSnapshotFact = cmdkernel.NewFact[logSnapshotSummary](120, "logSnapshot")

// The command owns one exact Store and console lifetime; no UI model, draft,
// current repository executor or global Store lookup is lent to its worker.
type diagnosticReadIntent struct {
	id                         string
	store                      *diagnostic.Store
	config                     diagnostic.Config
	plan                       logconsole.Transition
	generation, liveGeneration uint64
	installed                  bool
	result                     diagnosticReadResult
	panelBefore                feature.PanelSummary
	operationStore             *operation.Store
	operationBefore            feature.PanelSummary
}

type diagnosticReadResult struct {
	StoreRun  string `json:"storeRun"`
	Opened    bool   `json:"opened"`
	Refreshed bool   `json:"refreshed"`
	Complete  bool   `json:"complete"`
	Records   int    `json:"records"`
}

type diagnosticReadSnapshot struct {
	archive  []diagnostic.Entry
	cache    diagnosticLiveCache
	policy   diagnostic.Config
	dirty    bool
	captured time.Time
}

func diagnosticReadCommand(id string) bool {
	return id == "diagnostics.open" || id == "diagnostics.refresh"
}

func diagnosticReadAuxiliary(v *diagnosticReadIntent) *auxiliaryIntent {
	meta := logSnapshotSummary{StoreRun: v.store.Run(), Phase: "prepared"}
	return &auxiliaryIntent{logRead: v, before: cmdkernel.Target{Facts: cmdkernel.Facts{logConsoleFact.Of(&v.plan.Before)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{logConsoleFact.Of(&v.plan.After), logSnapshotFact.Of(&meta)}}}
}

func (a *App) resolveDiagnosticRead(id string, args cmdexec.Args, origin logconsole.OpenContext) (*diagnosticReadIntent, error) {
	if a.closing || (!diagnosticReadCommand(id) && id != "operations.diagnostics") {
		return nil, fmt.Errorf("日志读取命令不可用")
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	if diagnostic.Default == nil {
		return nil, fmt.Errorf("日志存储不可用")
	}
	if id == "diagnostics.open" && (origin.FromOperations || origin.Operation != "" || origin.Task != "") {
		return nil, fmt.Errorf("独立日志打开不能冒用操作关联合同")
	}
	if id == "diagnostics.refresh" {
		if reason := a.diagnosticCommandDisabled(id); reason != "" {
			return nil, fmt.Errorf("%s", reason)
		}
		if origin.FromOperations || origin.Operation != "" || origin.Task != "" {
			return nil, fmt.Errorf("刷新不能替换日志关联范围")
		}
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.diagnosticConsoleToken() {
		return nil, fmt.Errorf("日志控制台状态已变化，请重新查询")
	}
	v := &diagnosticReadIntent{id: id, store: diagnostic.Default, config: diagnostic.Default.Config(), generation: a.diagnostic.job.Seq + 1, liveGeneration: a.diagnostic.liveJob.Seq}
	panel, _ := a.panelAux("diagnostics")
	v.panelBefore = *panel
	v.result.StoreRun = v.store.Run()
	before := a.diagnosticConsoleState()
	v.plan = logconsole.Transition{Before: before, After: before}
	if id != "diagnostics.refresh" {
		if id == "operations.diagnostics" && !origin.FromOperations {
			return nil, fmt.Errorf("缺少原操作关联合同")
		}
		var err error
		v.plan, err = logconsole.Open(before, origin)
		if err != nil {
			return nil, err
		}
		if !a.diagnostic.listInitialized {
			v.plan.After.Follow = true
			v.plan.After.FollowEpoch++
			v.plan.ScrollToEnd = true
		}
	}
	return v, nil
}

func (a *App) diagnosticReadValid(v *diagnosticReadIntent) bool {
	if v == nil || a.closing || v.store == nil || diagnostic.Default != v.store || v.config != v.store.Config() {
		return false
	}
	if !v.installed {
		if v.id == "operations.diagnostics" && (v.operationStore == nil || a.actions != v.operationStore || a.actionView.session != v.operationBefore.Session || a.actionView.open != v.operationBefore.Visible || a.operationControlKey() != v.operationBefore.Key) {
			return false
		}
		return a.diagnosticConsoleState() == v.plan.Before && a.diagnostic.job.Seq+1 == v.generation && a.diagnostic.liveJob.Seq == v.liveGeneration
	}
	return a.diagnostic.consoleEpoch == v.plan.After.Epoch && (a.diagnostic.open || a.diagnostic.detailOpen) && a.diagnostic.job.Seq == v.generation
}

func (a *App) diagnosticReadTaskGuard(v *diagnosticReadIntent, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	if !a.diagnosticReadValid(v) || !v.installed || j != &a.diagnostic.job || generation != v.generation {
		return invalidLifecycleGuard()
	}
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "log-read:" + v.store.Run(), Generation: v.generation}, {Lane: "log-console", Generation: v.plan.After.Epoch}}}
}

// All IO and merge inputs belong to the captured Store. Workers never look up
// diagnostic.Default again or borrow a writable model/cache from the UI owner.
func readDiagnosticSnapshot(ctx context.Context, store *diagnostic.Store) (diagnosticReadSnapshot, error) {
	policy, before := store.Config(), store.Snapshot()
	archive, err := store.Archive(ctx)
	memory := store.Snapshot()
	cache := mergeLiveDiagnostics(diagnosticLiveCache{}, archive, memory, nil, store.Run())
	return diagnosticReadSnapshot{archive: archive, cache: cache, policy: policy, dirty: err != nil || !reflect.DeepEqual(before, memory) || policy != store.Config(), captured: time.Now()}, err
}

func (a *App) diagnosticSnapshotFact(phase string) logSnapshotSummary {
	d := &a.diagnostic
	return logSnapshotSummary{StoreRun: d.snapshotRun, Version: d.snapshotEpoch, Records: len(d.entries), Complete: d.snapshotComplete, Captured: d.captured.Format(time.RFC3339Nano), Phase: phase}
}

func (a *App) applyDiagnosticRead(e *cmdexec.Execution, v *diagnosticReadIntent) error {
	if e == nil || e.Kernel == nil || !e.Kernel.Running() || v == nil || v.installed || (!diagnosticReadCommand(v.id) && v.id != "operations.diagnostics") || v.id != e.Result.CommandID || !a.diagnosticReadValid(v) {
		return fmt.Errorf("缺少有效的正式日志读取合同")
	}
	if v.plan.Before != v.plan.After {
		before, after := cmdkernel.Target{Facts: cmdkernel.Facts{logConsoleFact.Of(&v.plan.Before)}}, cmdkernel.Target{Facts: cmdkernel.Facts{logConsoleFact.Of(&v.plan.After)}}
		kind := v.plan.Kind
		if v.id == "operations.diagnostics" {
			kind = "operations.diagnostics.opened"
			afterPanel := feature.PanelSummary{Panel: "diagnostics", Visible: true, Session: v.plan.After.Epoch, Selected: v.plan.After.Action, Key: cmdkernel.Key([]string{v.plan.After.Action, v.plan.After.Task})}
			feature.PanelFact.Set(&before, &v.panelBefore)
			feature.PanelFact.Set(&after, &afterPanel)
		}
		if err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: kind, Before: before, After: after}}, func() cmdkernel.StateToken {
			a.installDiagnosticConsole(&diagnosticConsoleIntent{plan: v.plan})
			a.diagnostic.listInitialized = true
			v.installed, v.result.Opened = true, true
			e.Result.Data = v.result
			return a.uiStateToken()
		}); err != nil {
			return err
		}
	} else {
		v.installed = true
		e.Result.Data = v.result
	}
	a.diagnostic.liveJob.Stop()
	if a.diagnostic.open {
		a.ownDiagnosticLifetime(v.store, v.plan.After.Epoch)
	}
	if v.id != "diagnostics.refresh" {
		a.coordinatePanelClose(e, "commands")
		a.coordinatePanelClose(e, "activity")
		if v.id == "operations.diagnostics" {
			a.coordinatePanelClose(e, "operations")
		}
	}

	store := v.store
	a.fileTask(&a.diagnostic.job, "diagnostics-read", func(ctx context.Context) (func(), error) {
		snapshot, err := readDiagnosticSnapshot(ctx, store)
		return func() {
			if failure := a.publishDiagnosticRead(e, v, snapshot, err); failure != nil {
				a.commandContentFailure(failure)
			}
		}, err
	})
	return nil
}

func (a *App) publishDiagnosticRead(e *cmdexec.Execution, v *diagnosticReadIntent, snapshot diagnosticReadSnapshot, readErr error) error {
	if e == nil || e.Kernel == nil || !e.Kernel.Running() || v == nil || !v.installed {
		return fmt.Errorf("缺少日志结果发布合同")
	}
	if !a.diagnosticReadValid(v) || a.commands.activeTask == nil || a.commands.activeTask.Execution != e || a.commands.activeTask.Slot != &a.diagnostic.job {
		return fmt.Errorf("原日志读取目标已变化")
	}

	before := a.diagnosticSnapshotFact("reading")
	after := logSnapshotSummary{StoreRun: v.store.Run(), Version: before.Version + 1, Records: len(snapshot.cache.entries), Complete: readErr == nil, Captured: snapshot.captured.Format(time.RFC3339Nano), Phase: "loaded"}
	kind := "log.snapshot.loaded"
	if readErr != nil {
		after.Phase, kind = "partial", "log.snapshot.partial"
	}
	swap := func() cmdkernel.StateToken {
		a.installDiagnosticReadSnapshot(snapshot, v.store.Run(), readErr == nil)
		v.result.Refreshed, v.result.Complete, v.result.Records = true, readErr == nil, len(snapshot.cache.entries)
		e.Result.Data = v.result
		return a.uiStateToken()
	}
	effects := []cmdkernel.Effect{{Kind: kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{logSnapshotFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{logSnapshotFact.Of(&after)}}}}
	task := a.commands.activeTask
	err := task.Kernel.Commit(a.diagnosticReadTaskGuard(v, task.Slot, task.Generation), effects, swap)
	if err != nil {
		return err
	}
	if readErr != nil {
		e.Fail("log_read_failed", readErr.Error())
		return readErr
	}
	return nil
}

// This value installation owns no command dispatch. User and independent
// lifecycle publishers decide their distinct fences and actual facts first.
func (a *App) installDiagnosticReadSnapshot(snapshot diagnosticReadSnapshot, run string, complete bool) {
	d := &a.diagnostic
	d.archived, d.liveCache, d.entries = snapshot.archive, snapshot.cache, snapshot.cache.entries
	d.archivePolicy, d.archiveDirty = snapshot.policy, snapshot.dirty
	d.lastArchivePoll, d.captured = snapshot.captured, snapshot.captured
	d.archiveFilter = diagnosticArchiveFilter{}
	d.failure = ""
	if !complete {
		d.failure = "archive-read-failed"
	}
	d.snapshotEpoch++
	d.snapshotRun, d.snapshotComplete = run, complete
	a.resolveDiagnosticDetail()
}
