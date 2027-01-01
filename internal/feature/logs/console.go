package logs

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
	"xggit/internal/logconsole"
)

var ConsoleFact = cmdkernel.NewFact[logconsole.State](130, "logConsole")

func consoleTarget(c logconsole.State) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{ConsoleFact.Of(&c)}}
}

// Request is the arguments of the commands that only name the console.
type Request struct {
	ProjectionToken string `json:"projectionToken,omitempty"`
}

type FilterRequest struct {
	Query           *string `json:"query,omitempty"`
	Source          *string `json:"source,omitempty"`
	Kind            *string `json:"kind,omitempty"`
	Result          *string `json:"result,omitempty"`
	Level           *string `json:"level,omitempty"`
	Repository      *string `json:"repository,omitempty"`
	Operation       *string `json:"operation,omitempty"`
	Task            *string `json:"task,omitempty"`
	Action          *string `json:"action,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
}

type SwitchRequest struct {
	Enabled         *bool  `json:"enabled"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

type RecordRequest struct {
	Target          string `json:"target"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

type SectionRequest struct {
	Section         string `json:"section"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

// decision changes what the console shows. It reads nothing.
type decision struct {
	plan      logconsole.Transition
	record    diagnostic.Entry
	closes    bool
	companion bool
	task      feature.TaskSummary // of the slots when it was prepared
	follow    feature.TaskSummary
	stopping  [2]bool // which of them it cancels
}

func (l *Engine) decide(h Host, command, token string, patch logconsole.Patch, target string) (feature.Intent[Host], error) {
	v, err := l.prepareDecision(h, command, token, patch, target)
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (l *Engine) prepareDecision(h Host, command, token string, patch logconsole.Patch, target string) (*decision, error) {
	if h.Closing() {
		return nil, fmt.Errorf("日志状态命令不可用")
	}
	if command != closeCommand {
		if reason := l.Unavailable(h, command); reason != "" {
			return nil, fmt.Errorf("%s", reason)
		}
	}
	if err := l.shownFor(h, token); err != nil {
		return nil, err
	}
	v := &decision{closes: command == closeCommand,
		task:   feature.TaskSummary{Name: "diagnostic-read", Generation: l.task.Seq},
		follow: feature.TaskSummary{Name: "diagnostic-follow", Generation: l.follow.Seq}}
	if target != "" {
		e, ok := l.find(target)
		if !ok {
			return nil, fmt.Errorf("日志记录不存在或已不再保留：%s", target)
		}
		v.record = e
	}
	plan, err := logconsole.Prepare(command, l.Console(), patch, logconsole.Record{Key: target, Task: v.record.Kind == "app", HasOutput: v.record.Detail != nil})
	if err != nil {
		return nil, err
	}
	v.plan = plan
	if v.closes {
		v.stopping = [2]bool{l.task.Busy, l.follow.Busy}
	}
	return v, nil
}

func prepareClose(h Host, args Request) (feature.Intent[Host], error) {
	return h.Logs().decide(h, closeCommand, args.ProjectionToken, logconsole.Patch{}, "")
}

func prepareFilter(h Host, args FilterRequest) (feature.Intent[Host], error) {
	fields, task := map[string]string{}, ""
	for name, value := range map[string]*string{"query": args.Query, "source": args.Source, "kind": args.Kind, "result": args.Result, "level": args.Level, "repository": args.Repository, "operation": args.Operation, "action": args.Action, "task": args.Task} {
		if value != nil {
			fields[name] = *value
		}
	}
	if args.Task != nil {
		task = *args.Task
	}
	return h.Logs().decide(h, "diagnostics.filter", args.ProjectionToken, logconsole.Patch{Fields: fields}, task)
}

func prepareClear(h Host, args Request) (feature.Intent[Host], error) {
	return h.Logs().decide(h, "diagnostics.filters.clear", args.ProjectionToken, logconsole.Patch{}, "")
}

func switched(enabled *bool) logconsole.Patch {
	return logconsole.Patch{Enabled: enabled != nil && *enabled, HasEnabled: enabled != nil}
}

func prepareFollow(h Host, args SwitchRequest) (feature.Intent[Host], error) {
	return h.Logs().decide(h, "diagnostics.follow", args.ProjectionToken, switched(args.Enabled), "")
}

func prepareWrap(h Host, args SwitchRequest) (feature.Intent[Host], error) {
	return h.Logs().decide(h, "diagnostics.wrap", args.ProjectionToken, switched(args.Enabled), "")
}

func prepareSelect(h Host, args RecordRequest) (feature.Intent[Host], error) {
	return h.Logs().decide(h, "diagnostics.select", args.ProjectionToken, logconsole.Patch{}, args.Target)
}

func prepareTask(h Host, args RecordRequest) (feature.Intent[Host], error) {
	return h.Logs().decide(h, "diagnostics.task", args.ProjectionToken, logconsole.Patch{}, args.Target)
}

func prepareCloseRecord(h Host, args Request) (feature.Intent[Host], error) {
	return h.Logs().decide(h, "diagnostics.detail.close", args.ProjectionToken, logconsole.Patch{}, "")
}

func prepareSection(h Host, args SectionRequest) (feature.Intent[Host], error) {
	return h.Logs().decide(h, "diagnostics.section", args.ProjectionToken, logconsole.Patch{Section: args.Section}, "")
}

// CloseConsole keeps panel.close and an attached dismissal on the same
// validation path. Only the latter publishes for the diagnostics source.
func CloseConsole(h Host, token string, companion bool) (feature.Intent[Host], error) {
	v, err := h.Logs().prepareDecision(h, closeCommand, token, logconsole.Patch{}, "")
	if err != nil {
		return nil, err
	}
	v.companion = companion
	return v, nil
}

func (v *decision) Start(Host) (feature.Start, error) {
	return feature.Start{Target: consoleTarget(v.plan.After), Release: func() { v.record = diagnostic.Entry{} }}, nil
}

func (v *decision) Apply(h Host, e *cmdexec.Execution) error {
	l := h.Logs()
	if h.Closing() || l.Console() != v.plan.Before || l.task.Seq != v.task.Generation || l.follow.Seq != v.follow.Generation {
		return fmt.Errorf("日志控制台目标已变化")
	}
	effects := []cmdkernel.Effect{}
	if v.plan.Before != v.plan.After {
		effects = append(effects, cmdkernel.Effect{Kind: v.plan.Kind, Before: consoleTarget(v.plan.Before), After: consoleTarget(v.plan.After)})
	}
	for i, task := range []feature.TaskSummary{v.task, v.follow} {
		if v.stopping[i] {
			effects = append(effects, cancelEffect(task))
		}
	}
	if len(effects) == 0 {
		return nil
	}
	install := func() cmdkernel.StateToken {
		l.install(v.plan, v.record)
		return h.StateToken()
	}
	var err error
	if v.companion {
		err = e.Kernel.CommitRelated("diagnostics", cmdkernel.Guard{}, cmdkernel.Guard{}, effects, install)
	} else {
		err = e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, install)
	}
	if err != nil {
		return err
	}
	if v.stopping[0] && l.task.Seq == v.task.Generation {
		l.task.Stop()
	}
	if v.stopping[1] && l.follow.Seq == v.follow.Generation {
		l.follow.Stop()
	}
	if !v.plan.After.Open {
		l.release()
	}
	return nil
}

func cancelEffect(before feature.TaskSummary) cmdkernel.Effect {
	after := before
	after.Requested = true
	target := func(t feature.TaskSummary) cmdkernel.Target {
		return cmdkernel.Target{Facts: cmdkernel.Facts{feature.TaskFact.Of(&t)}}
	}
	return cmdkernel.Effect{Kind: "task.cancel.requested", Before: target(before), After: target(after)}
}
