package cli

import (
	"context"
	"xggit/internal/automation"
)

type Status struct {
	FeedbackEnabled     bool           `json:"feedbackEnabled"`
	FeedbackActive      bool           `json:"feedbackActive"`
	FeedbackCount       int            `json:"feedbackCount"`
	ReportVisible       bool           `json:"reportVisible"`
	UsageRecording      bool           `json:"usageRecording"`
	UsageActive         bool           `json:"usageActive"`
	UsageCount          int            `json:"usageCount"`
	MarkCount           int            `json:"markCount"`
	ContentRead         bool           `json:"contentRead"`
	ContextLimits       map[string]int `json:"contextLimits"`
	ResultNotifications string         `json:"resultNotifications"`
	Enabled             bool           `json:"enabled"`
	Running             bool           `json:"running"`
	ReadOnly            bool           `json:"readOnly"`
	Error               string         `json:"error,omitempty"`
	InstanceID          string         `json:"instanceId,omitempty"`
	RunID               string         `json:"runId,omitempty"`
	Protocol            int            `json:"protocol"`
	CLIPath             string         `json:"cliPath,omitempty"`
	StateDirectory      string         `json:"stateDirectory"`
}

type Settings struct{ Enabled, ContentRead, Feedback, Usage bool }

// CommandAccess contains connection and authorization inputs. Report contents have
// their own revision for the actions that operate on those records.
func (s Status) CommandAccess() Status {
	return Status{
		Enabled: s.Enabled, Running: s.Running, ReadOnly: s.ReadOnly, Error: s.Error,
		InstanceID: s.InstanceID, RunID: s.RunID, Protocol: s.Protocol,
		CLIPath: s.CLIPath, StateDirectory: s.StateDirectory,
		ContentRead: s.ContentRead, ContextLimits: s.ContextLimits, MarkCount: s.MarkCount,
		UsageRecording: s.UsageRecording, UsageActive: s.UsageActive, FeedbackEnabled: s.FeedbackEnabled,
		FeedbackActive: s.FeedbackActive, ResultNotifications: s.ResultNotifications, ReportVisible: s.ReportVisible,
	}
}

type RunStatus struct {
	Instance, Run, Directory, Error string
	MarkCount                       int
	ReportVisible                   bool
}

func ServiceStatus(server *automation.Server, opts Settings, current RunStatus) Status {
	active, count := server.UsageState()
	feedback, n := server.FeedbackState()
	return Status{ReportVisible: current.ReportVisible, FeedbackEnabled: opts.Feedback, FeedbackActive: feedback, FeedbackCount: n, UsageRecording: opts.Usage, UsageActive: active, UsageCount: count, MarkCount: current.MarkCount, ContentRead: opts.ContentRead, ContextLimits: map[string]int{"lines": ContextLines, "bytes": ContextBytes},
		Enabled: opts.Enabled, Running: server != nil, ReadOnly: false, Error: current.Error,
		InstanceID: current.Instance, RunID: current.Run, Protocol: automation.CLIProtocol, CLIPath: Path(), StateDirectory: current.Directory}
}

// ListenerPlan describes a single UI-thread reconciliation. Do not start
// or remove discovery while another workspace owner holds the state lock.
type ListenerPlan struct{ Stop, ClearDiscovery, DropContent, Sync, Start, Blocked bool }

func PlanListener(closing, enabled, content, running, ready, blocked bool) ListenerPlan {
	if closing || !enabled {
		return ListenerPlan{Stop: true, ClearDiscovery: !closing && !blocked && ready}
	}
	plan := ListenerPlan{DropContent: !content, Sync: running}
	if !running && ready {
		plan.Blocked = blocked
		plan.Start = !blocked
	}
	return plan
}

// LocalHandler rejects remote access before handing a request to the UI.
func LocalHandler(query automation.Query) automation.Query {
	return func(ctx context.Context, req automation.Request) automation.Response {
		if !req.Local {
			return Error("context_removed")
		}
		return query(ctx, req)
	}
}
