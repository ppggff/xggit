package main

import (
	"context"
	"io"
	"slices"
	"strings"
	"time"

	"xggit/internal/automation"
)

// Forward diagnostics untouched. reportError supplies the structured error
// code directly, so no output bytes ever need to be parsed or retained.
type usageDiagnostic struct {
	io.Writer
	endpoint automation.Discovery
	event    automation.UsageEvent
	start    time.Time
}

func beginUsage(args, command []string, diag io.Writer) *usageDiagnostic {
	var opts options
	for i := 0; i < len(args); i++ {
		key := args[i]
		if key == "--" {
			args = args[:i]
			break
		}
		if key != "--state-dir" && key != "--instance" {
			continue
		}
		i++
		if i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "--") {
			return nil
		}
		if key == "--instance" {
			if opts.instance != "" {
				return nil
			}
			opts.instance = args[i]
		} else {
			if opts.directory != "" {
				return nil
			}
			opts.directory = args[i]
		}
	}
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
	event := automation.UsageEvent{Command: name, All: slices.Contains(args, "--all"), JSON: slices.Contains(args, "--json"), Cursor: slices.Contains(args, "--cursor"), Guarded: slices.Contains(args, "--if-view") || slices.Contains(args, "--if-selection")}
	if d.UsageEpoch != "" {
		event.CallID = automation.NewCallID()
	}
	if name == "diff files" || name == "diff read" || name == "compare" {
		start := 2
		if name == "compare" {
			start = 1
		}
		if len(command) >= start+2 && !strings.HasPrefix(command[start], "--") {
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
	automation.ReportUsage(ctx, u.endpoint, u.event)
}
