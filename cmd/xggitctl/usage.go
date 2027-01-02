package main

import (
	"context"
	"io"
	"strings"
	"time"

	"xggit/internal/automation"
)

// usageWait bounds how long recording a call may hold up its result. An event
// that takes longer is lost.
var usageWait = 150 * time.Millisecond

// Forward diagnostics untouched. reportError supplies the structured error
// code directly, so no output bytes ever need to be parsed or retained.
type usageDiagnostic struct {
	io.Writer
	endpoint automation.Discovery
	event    automation.UsageEvent
	start    time.Time
}

func beginUsage(invocation cliInvocation, diag io.Writer) *usageDiagnostic {
	if invocation.invalidConnection {
		return nil
	}
	opts, command := invocation.connectionOptions(), invocation.words
	dir, err := cliDirectory(opts)
	if err != nil {
		return nil
	}
	d, err := automation.ReadDiscoveryFile(automation.DiscoveryPath(dir))
	if err != nil || d.Version != automation.CLIProtocol || d.UsageEpoch == "" && d.FeedbackEpoch == "" || opts.instance != "" && opts.instance != d.Instance {
		return nil
	}

	name := automation.UsageCommand(strings.Join(command[:min(len(command), 2)], " "))
	if name == "unknown" {
		name = automation.UsageCommand(command[0])
	}
	event := automation.UsageEvent{Command: name, All: invocation.has("--all"), JSON: invocation.has("--json"), Cursor: invocation.has("--cursor"), Guarded: invocation.has("--if-view") || invocation.has("--if-selection")}
	if d.UsageEpoch != "" {
		event.CallID = automation.NewCallID()
	}
	if name == "diff files" || name == "diff read" || name == "compare" {
		start := 2
		if name == "compare" {
			start = 1
		}
		if len(command) >= start+2 {
			event.Comparison = "revisions"
			switch command[start] + " " + command[start+1] {
			case "HEAD INDEX", "HEAD WORKTREE", "INDEX WORKTREE":
				event.Comparison = command[start] + " " + command[start+1]
			}
		}
	}
	return &usageDiagnostic{Writer: diag, endpoint: d, event: event, start: time.Now()}
}
func (u *usageDiagnostic) failure(err *automation.Error) {
	u.event.Result = err.Code
	if err.Code != "invalid_arguments" {
		return
	}
	switch {
	case strings.HasPrefix(err.Message, "unknown command"):
		u.event.Issue = "unknown_command"
	case strings.HasPrefix(err.Message, "unsupported option"):
		u.event.Issue = "unsupported_option"
	case strings.HasPrefix(err.Message, "missing value") || strings.HasPrefix(err.Message, "missing argument"):
		u.event.Issue = "missing_value"
	case strings.HasPrefix(err.Message, "duplicate --"):
		u.event.Issue = "duplicate_option"
	case strings.HasPrefix(err.Message, "--all requires"):
		u.event.Issue = "all_conflict"
	}
}
func (u *usageDiagnostic) finish(ctx context.Context, exit int) {
	if u.endpoint.UsageEpoch == "" {
		return
	}
	u.event.DurationMS = time.Since(u.start).Milliseconds()
	if exit == 0 {
		u.event.Result = "ok"
	} else if u.event.Result == "" {
		u.event.Result = "other_error"
	}
	ctx, cancel := context.WithTimeout(ctx, usageWait)
	defer cancel()
	automation.ReportUsage(ctx, u.endpoint, u.event)
}
