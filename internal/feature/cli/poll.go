package cli

import (
	"context"
	"encoding/json"
	"time"
	"xggit/internal/automation"
)

type View[W any] struct {
	Search        Data              `json:"search,omitempty"`
	HistoryWindow *W                `json:"historyWindow,omitempty"`
	HistoryResult string            `json:"historyResult,omitempty"`
	SchemaVersion int               `json:"schemaVersion"`
	Instance      string            `json:"instanceId"`
	Run           string            `json:"runId"`
	Repository    string            `json:"repository,omitempty"`
	Page          string            `json:"page,omitempty"`
	Kind          string            `json:"kind,omitempty"`
	Readiness     string            `json:"readiness"`
	Reason        string            `json:"reason,omitempty"`
	View          string            `json:"viewToken,omitempty"`
	Selected      *ViewTarget       `json:"selectedTarget,omitempty"`
	Displayed     *ViewTarget       `json:"displayedTarget,omitempty"`
	Selection     []ViewTarget      `json:"selection"`
	Targets       []ViewTarget      `json:"targets,omitempty"`
	Panels        map[string]bool   `json:"panels,omitempty"`
	Focus         string            `json:"focus,omitempty"`
	Jobs          []string          `json:"jobs,omitempty"`
	Actions       map[string]string `json:"actions,omitempty"`
	MarkCount     int               `json:"markCount"`
	Find          *FindView[W]      `json:"find,omitempty"`
}

type FindView[W any] struct {
	Scope        string `json:"scope,omitempty"`
	LocateStatus string `json:"locateStatus,omitempty"`
	Status       string `json:"status,omitempty"`
	Background   Data   `json:"background,omitempty"`
	Window       *W     `json:"window,omitempty"`
	CanRetry     bool   `json:"canRetry,omitempty"`
	Error        string `json:"error,omitempty"`

	Incomplete   bool        `json:"incomplete,omitempty"`
	Availability string      `json:"availability"`
	ViewToken    string      `json:"viewToken,omitempty"`
	Page         string      `json:"page,omitempty"`
	Mode         string      `json:"mode,omitempty"`
	Count        int         `json:"matchCount"`
	Index        int         `json:"currentIndex"`
	Target       *ViewTarget `json:"currentTarget,omitempty"`
}

// Submit the gesture once. All timer ticks observe its original receipt.
func Poll[W any](ctx context.Context, req automation.Request, onUI func(context.Context, func() automation.Response) automation.Response, execute func(automation.Request, automation.UIRequest) automation.Response) automation.Response {
	r, err := automation.DecodeUIRequest(req)
	if err != nil {
		return Error("invalid_arguments")
	}
	if req.Method == "cli.ui.find" && req.Local && r.Operation == "" {
		r.Operation = automation.NewCallID()
	}
	poll := func() automation.Response { return execute(req, r) }
	result := onUI(ctx, poll)
	if req.WaitMillis == 0 || result.Error != nil || result.Ready {
		return result
	}
	if req.Method == "cli.ui.find" {
		// Only the initial call may mutate. All timer ticks observe its receipt.
		req.Method = "cli.ui.find.result"
		r = automation.UIRequest{Operation: r.Operation}
	}
	if req.Method == "cli.ui.state" && r.Page == "" {
		var state View[W]
		if json.Unmarshal(result.Data, &state) == nil {
			r.Page = state.Page
		}
	}
	if req.Method == "cli.ui.show" {
		r.Operation = OperationID(result.Data)
		if r.Operation == "" {
			return result
		}
		req.Method = "cli.ui.result"
	}
	deadline := time.NewTimer(time.Duration(req.WaitMillis) * time.Millisecond)
	defer deadline.Stop()
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	for !result.Ready && result.Error == nil {
		select {
		case <-ctx.Done():
			return Error("query_canceled")
		case <-deadline.C:
			return result
		case <-ticker.C:
			result = onUI(ctx, poll)
		}
	}
	return result
}
