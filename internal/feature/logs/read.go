package logs

import (
	"context"
	"fmt"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
	"xggit/internal/logconsole"
)

// SnapshotSummary names one reading of the store in receipts.
type SnapshotSummary struct {
	StoreRun string `json:"storeRun"`
	Version  uint64 `json:"version"`
	Records  int    `json:"records"`
	Complete bool   `json:"complete"`
	Captured string `json:"captured"`
	Phase    string `json:"phase"`
}

var SnapshotFact = cmdkernel.NewFact[SnapshotSummary](120, "logSnapshot")

// ReadResult is the result of diagnostics.open and diagnostics.refresh.
type ReadResult struct {
	StoreRun  string `json:"storeRun"`
	Opened    bool   `json:"opened"`
	Refreshed bool   `json:"refreshed"`
	Complete  bool   `json:"complete"`
	Records   int    `json:"records"`
}

// reading is one command that reads the whole store. It opens the console first
// unless it only refreshes it.
type reading struct {
	h            Host
	store        *diagnostic.Store
	config       diagnostic.Config
	plan         logconsole.Transition
	linked       bool // opened from the operation history
	panel        feature.PanelSummary
	task, follow uint64 // generations of the slots
	started      bool
	result       ReadResult
}

func prepareOpen(h Host, args Request) (feature.Intent[Host], error) {
	return openConsole(h, args.ProjectionToken, logconsole.OpenContext{})
}

// OpenLinked opens the console for one operation of the history, or for one of
// its tasks. The command belongs to the application, which knows both.
func OpenLinked(h Host, operation, task string) (feature.Intent[Host], error) {
	return openConsole(h, "", logconsole.OpenContext{FromOperations: true, Operation: operation, Task: task})
}

func openConsole(h Host, token string, origin logconsole.OpenContext) (feature.Intent[Host], error) {
	v, err := newReading(h, token)
	if err != nil {
		return nil, err
	}
	if v.plan, err = logconsole.Open(v.plan.Before, origin); err != nil {
		return nil, err
	}
	v.linked = origin.FromOperations
	if !h.Logs().State.initialized {
		v.plan.After.Follow = true
		v.plan.After.FollowEpoch++
	}
	return v, nil
}

func prepareRefresh(h Host, args Request) (feature.Intent[Host], error) {
	if reason := h.Logs().Unavailable(h, refreshCommand); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	v, err := newReading(h, args.ProjectionToken)
	if err != nil {
		return nil, err
	}
	return v, nil
}

func newReading(h Host, token string) (*reading, error) {
	l, store := h.Logs(), h.Store()
	switch {
	case h.Closing():
		return nil, fmt.Errorf("日志读取命令不可用")
	case !h.Environment().Window:
		return nil, fmt.Errorf("此命令需要应用窗口")
	case store == nil:
		return nil, fmt.Errorf("日志存储不可用")
	}
	if err := l.shownFor(h, token); err != nil {
		return nil, err
	}
	now := l.Console()
	return &reading{h: h, store: store, config: store.Config(), plan: logconsole.Transition{Before: now, After: now}, panel: l.PanelSummary(), task: l.task.Seq + 1, follow: l.follow.Seq, result: ReadResult{StoreRun: store.Run()}}, nil
}

func (v *reading) Start(Host) (feature.Start, error) {
	target := consoleTarget(v.plan.After)
	SnapshotFact.Set(&target, &SnapshotSummary{StoreRun: v.store.Run(), Phase: "prepared"})
	return feature.Start{Target: target, Release: func() { v.store = nil }}, nil
}

// valid reports whether the store, the console and the slots are still those
// that the command was prepared for.
func (v *reading) valid() bool {
	l := v.h.Logs()
	if v.h.Closing() || v.store == nil || v.h.Store() != v.store || v.config != v.store.Config() {
		return false
	}
	if !v.started {
		return l.Console() == v.plan.Before && l.task.Seq+1 == v.task && l.follow.Seq == v.follow
	}
	return l.State.Session() == v.plan.After.Epoch && l.State.Shown() && l.task.Seq == v.task
}

func (v *reading) TaskGuard(generation uint64) cmdkernel.Guard {
	if !v.started || !v.valid() || generation != v.task {
		return feature.Gone()
	}
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "log-read:" + v.store.Run(), Generation: v.task}, {Lane: "log-console", Generation: v.plan.After.Epoch}}}
}

func (v *reading) opened() cmdkernel.Effect {
	effect := cmdkernel.Effect{Kind: v.plan.Kind, Before: consoleTarget(v.plan.Before), After: consoleTarget(v.plan.After)}
	if v.linked {
		c := v.plan.After
		effect.Kind = "operations.diagnostics.opened"
		feature.PanelFact.Set(&effect.Before, &v.panel)
		feature.PanelFact.Set(&effect.After, &feature.PanelSummary{Panel: "diagnostics", Visible: true, Session: c.Epoch, Selected: c.Action, Key: cmdkernel.Key([]string{c.Action, c.Task})})
	}
	return effect
}

func (v *reading) Apply(h Host, e *cmdexec.Execution) error {
	l, answer := h.Logs(), h.CommandWork().Answer(e)
	if v.started || !v.valid() {
		return fmt.Errorf("缺少有效的正式日志读取合同")
	}
	opens := v.plan.Before != v.plan.After
	if opens {
		if err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{v.opened()}, func() cmdkernel.StateToken {
			l.install(v.plan, diagnostic.Entry{})
			l.State = l.State.opened()
			v.result.Opened = true
			answer.Report(v.result)
			return h.StateToken()
		}); err != nil {
			return err
		}
	} else {
		answer.Report(v.result)
	}
	v.started = true
	l.follow.Stop()
	if l.State.Open() {
		l.own(h, v.store)
	}
	if opens {
		h.Raise(e, v.linked)
	}
	store := v.store
	h.CommandWork().Worker(e, &l.task)(feature.Work{Name: "diagnostics-read", Do: func(ctx context.Context) (func(feature.Answer), error) {
		found, err := read(ctx, store)
		return func(answer feature.Answer) { v.publish(answer, found, err) }, err
	}})
	return nil
}

func (v *reading) publish(answer feature.Answer, found Snapshot, readErr error) {
	if err := v.h.Logs().publish(answer, found, readErr, func() {
		v.result.Refreshed, v.result.Complete, v.result.Records = true, readErr == nil, len(found.live.entries)
		answer.Report(v.result)
	}); err == nil && readErr != nil {
		answer.FailContent("log_read_failed", readErr.Error())
	}
}

func (l *Engine) snapshotSummary(phase string) SnapshotSummary {
	c := &l.content
	return SnapshotSummary{StoreRun: c.run, Version: c.version, Records: len(c.entries), Complete: c.complete, Captured: c.captured.Format(time.RFC3339Nano), Phase: phase}
}

// publish installs a reading of the store for a command. A reading without the
// archive still shows what is in memory.
func (l *Engine) publish(answer feature.Answer, found Snapshot, readErr error, installed func()) error {
	before := l.snapshotSummary("reading")
	after := SnapshotSummary{StoreRun: found.run, Version: before.Version + 1, Records: len(found.live.entries), Complete: readErr == nil, Captured: found.captured.Format(time.RFC3339Nano), Phase: "loaded"}
	kind := "log.snapshot.loaded"
	if readErr != nil {
		after.Phase, kind = "partial", "log.snapshot.partial"
	}
	target := func(s SnapshotSummary) cmdkernel.Target {
		return cmdkernel.Target{Facts: cmdkernel.Facts{SnapshotFact.Of(&s)}}
	}
	return answer.Commit([]cmdkernel.Effect{{Kind: kind, Before: target(before), After: target(after)}}, func() {
		l.Adopt(found)
		installed()
	})
}
