package app

import (
	"fmt"
	"strconv"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
	"xggit/internal/logconsole"
)

var logConsoleFact = cmdkernel.NewFact[logconsole.State](130, "logConsole")

type diagnosticConsoleIntent struct {
	plan               logconsole.Transition
	record             diagnostic.Entry
	read, live         uint64
	stopRead, stopLive bool
}

func diagnosticConsoleCommand(id string) bool { return logconsole.StateCommand(id) }

func (a *App) diagnosticConsoleState() logconsole.State {
	d := &a.diagnostic
	v := logconsole.State{FromOperations: d.fromOperations, Open: d.open, Epoch: d.consoleEpoch, Query: d.query, Source: diagnosticSourceID(d.source), Kind: diagnosticKindID(d.kind), Result: diagnosticResultID(d.filter), Level: diagnosticLevelID(d.level), Repository: d.repository, Operation: d.operation, Action: d.actionID, Follow: d.follow, FollowEpoch: d.followEpoch}
	if d.taskID != 0 {
		v.Task = fmt.Sprintf("%s/%d", d.taskRun, d.taskID)
	}
	v.Detail = logconsole.Detail{Open: d.detailOpen, Epoch: d.detailEpoch, Loaded: d.detailLoaded, HasOutput: d.detailLoaded && d.detail.Detail != nil, Section: diagnosticSectionID(d.detailSection), Wrap: d.detailWrap}
	if d.detail.ID != 0 {
		v.Detail.Key = diagnosticKey(d.detail)
	}
	return v
}

func (a *App) diagnosticConsoleToken() string {
	return "log-console:" + a.commandRun() + ":" + cmdkernel.Key(a.diagnosticConsoleState())
}

func (a *App) resolveDiagnosticConsole(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
	if a.closing || !diagnosticConsoleCommand(id) {
		return nil, fmt.Errorf("日志状态命令不可用")
	}
	if id != "diagnostics.close" {
		if reason := a.diagnosticCommandDisabled(id); reason != "" {
			return nil, fmt.Errorf("%s", reason)
		}
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.diagnosticConsoleToken() {
		return nil, fmt.Errorf("日志控制台状态已变化，请重新查询")
	}
	patch := logconsole.Patch{Fields: map[string]string{}, Section: args.Section}
	if args.Enabled != nil {
		patch.Enabled, patch.HasEnabled = *args.Enabled, true
	}
	if args.Query != nil {
		patch.Fields["query"] = *args.Query
	}
	for field, value := range map[string]string{"source": args.Source, "kind": args.Kind, "result": args.Result, "level": args.Level, "repository": args.Repository, "operation": args.Operation, "action": args.Action, "task": args.Task} {
		if args.Present[field] {
			patch.Fields[field] = value
		}
	}
	v := &diagnosticConsoleIntent{read: a.diagnostic.job.Seq, live: a.diagnostic.liveJob.Seq}
	key := ""
	if id == "diagnostics.select" || id == "diagnostics.task" {
		key = args.Target
	} else if task, provided := patch.Fields["task"]; provided {
		key = task
	}
	if key != "" {
		e, err := a.diagnosticRecord(key)
		if err != nil {
			return nil, err
		}
		v.record = diagnostic.CloneEntry(e)
	}
	var err error
	v.plan, err = logconsole.Prepare(id, a.diagnosticConsoleState(), patch, logconsole.Record{Key: key, Task: v.record.Kind == "app", HasOutput: v.record.Detail != nil})
	if err != nil {
		return nil, err
	}
	if id == "diagnostics.close" {
		v.stopRead, v.stopLive = a.diagnostic.job.Busy, a.diagnostic.liveJob.Busy
	}
	return &auxiliaryIntent{logConsole: v, before: cmdkernel.Target{Facts: cmdkernel.Facts{logConsoleFact.Of(&v.plan.Before)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{logConsoleFact.Of(&v.plan.After)}}}, nil
}

func (a *App) applyDiagnosticConsole(e *cmdexec.Execution, v *diagnosticConsoleIntent) error {
	if e == nil || e.Kernel == nil || !e.Kernel.Running() || v == nil || a.closing || a.diagnosticConsoleState() != v.plan.Before || a.diagnostic.job.Seq != v.read || a.diagnostic.liveJob.Seq != v.live {
		return fmt.Errorf("日志控制台目标已变化")
	}
	effects := []cmdkernel.Effect{}
	if v.plan.Before != v.plan.After {
		effects = append(effects, cmdkernel.Effect{Kind: v.plan.Kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{logConsoleFact.Of(&v.plan.Before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{logConsoleFact.Of(&v.plan.After)}}})
	}
	for _, target := range []struct {
		stop       bool
		name       string
		generation uint64
	}{{v.stopRead, "diagnostic-read", v.read}, {v.stopLive, "diagnostic-follow", v.live}} {
		if !target.stop {
			continue
		}
		before := feature.TaskSummary{Name: target.name, Generation: target.generation}
		after := before
		after.Requested = true
		effects = append(effects, cmdkernel.Effect{Kind: "task.cancel.requested", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.TaskFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.TaskFact.Of(&after)}}})
	}
	if len(effects) == 0 {
		return nil
	}
	if err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, func() cmdkernel.StateToken { a.installDiagnosticConsole(v); return a.uiStateToken() }); err != nil {
		return err
	}
	if v.stopRead && a.diagnostic.job.Seq == v.read {
		a.diagnostic.job.Stop()
	}
	if v.stopLive && a.diagnostic.liveJob.Seq == v.live {
		a.diagnostic.liveJob.Stop()
	}
	if !v.plan.After.Open {
		a.releaseDiagnosticLifetime()
	}
	return nil
}

// Only a prepared user publication uses this installer. Startup continues to
// install its independent savedLogView and never prepares a user intention.
func (a *App) installDiagnosticConsole(v *diagnosticConsoleIntent) {
	d, s := &a.diagnostic, v.plan.After
	d.open, d.consoleEpoch = s.Open, s.Epoch
	d.fromOperations = s.FromOperations
	d.query, d.repository, d.operation, d.actionID = s.Query, s.Repository, s.Operation, s.Action
	d.source = map[string]string{"current": "本次运行", "previous": "上次运行", "all": "全部运行"}[s.Source]
	d.kind = map[string]string{"all": "全部类型", "app": "应用任务", "git": "Git 调用"}[s.Kind]
	d.filter = map[string]string{"all": "全部", "abnormal": "仅异常", "running": "正在运行"}[s.Result]
	d.level = s.Level
	if s.Level == "all" {
		d.level = "全部级别"
	}
	d.taskRun, d.taskID = "", 0
	if i := strings.LastIndex(s.Task, "/"); i >= 0 {
		d.taskRun = s.Task[:i]
		d.taskID, _ = strconv.ParseUint(s.Task[i+1:], 10, 64)
	}
	d.follow, d.followEpoch = s.Follow, s.FollowEpoch

	d.detailOpen, d.detailLoaded, d.detailWrap, d.detailEpoch = s.Detail.Open, s.Detail.Loaded, s.Detail.Wrap, s.Detail.Epoch
	d.detailSection = s.Detail.Section
	if s.Detail.Section == "command" {
		d.detailSection = "命令"
	}
	if v.plan.ResetDetail {
		d.detail = diagnostic.CloneEntry(v.record)
		d.detailTexts, d.detailNotes, d.detailReading = nil, nil, nil
	}
}
