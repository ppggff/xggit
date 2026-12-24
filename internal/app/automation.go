package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

type automationRuntime struct {
	reportSession uint64
	server        *automation.Server
	err           string
	sourceRefs    map[string]cliSourceReference
	sourceOrder   []string
	selectionRefs map[string]string
	ui            cliUIRuntime
	objectOps     map[string]string
}
type UIAutomationState struct {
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

func automationDirectory() string { p, _ := filepath.Abs(filepath.Dir(prefPath())); return p }
func (a *App) automationState() UIAutomationState {
	instance, _ := a.cliInstance()
	markCount := 0
	if s := a.current(); s != nil && s.current() != nil {
		markCount = cliMarkItemCount(a.activeCLIMarks(s, s.current()))
	}
	active, count := a.automation.server.UsageState()
	feedback, n := a.automation.server.FeedbackState()
	return UIAutomationState{ReportVisible: a.cliReportVisible(), FeedbackEnabled: a.prefs.CLIFeedback, FeedbackActive: feedback, FeedbackCount: n, UsageRecording: a.prefs.CLIUsageRecording, UsageActive: active, UsageCount: count, MarkCount: markCount, ContentRead: a.prefs.AutomationContentRead, ContextLimits: map[string]int{"lines": automationContextLines, "bytes": automationContextBytes},
		Enabled: a.prefs.AutomationEnabled, Running: a.automation.server != nil, ReadOnly: false, Error: a.automation.err,
		InstanceID: instance, RunID: a.commands.run, Protocol: automation.CLIProtocol, CLIPath: cliPath(), StateDirectory: automationDirectory()}
}

// UI-thread owned. Shutdown never waits for a queued UI callback.
func (a *App) reconcileAutomation() {
	if a.closing || !a.prefs.AutomationEnabled {
		a.automation.reportSession = 0
		a.automation.server.Close()
		a.automation.server = nil
		a.automation.sourceRefs, a.automation.sourceOrder, a.automation.selectionRefs = nil, nil, nil
		a.automation.ui = cliUIRuntime{}
		a.automation.objectOps = nil
		a.automation.err = ""
		if !a.closing && (a.resume == nil || !a.resume.blocked) && (a.win != nil || a.uiPost != nil) {
			automation.ClearDiscovery(automationDirectory())
		}
		return
	}
	if !a.prefs.AutomationContentRead {
		for number, group := range a.automation.ui.marks {
			for _, item := range group.Items {
				if item.Target.Start > 0 {
					delete(a.automation.ui.marks, number)
					break
				}
			}
		}
	}
	if a.automation.server != nil {
		a.syncCLIUsage()
		return
	}
	if a.win == nil && a.uiPost == nil {
		return
	}
	if a.resume != nil && a.resume.blocked {
		a.automation.err = a.tr("会话状态存储不可用")
		return
	}
	instance, err := a.cliInstance()
	if err != nil {
		a.automation.err = err.Error()
		return
	}
	server, err := automation.StartCLI(automationDirectory(), instance, a.commandRun(), func(ctx context.Context, req automation.Request) automation.Response {
		if !req.Local {
			return automationError("context_removed")
		}
		return a.queryAutomation(ctx, req)
	})
	if err != nil {
		a.automation.err = a.tr("CLI 连接启动失败")
		return
	}
	a.automation.server = server
	a.syncCLIUsage()
}
func (a *App) syncCLIUsage() {
	a.automation.reportSession = 0
	a.automation.err = ""
	if err := a.automation.server.ConfigureReports(a.prefs.CLIUsageRecording, a.prefs.CLIFeedback, false); err != nil {
		a.automation.err = a.tr("无法更新 CLI 使用记录状态")
	}
}
func automationError(code string) automation.Response {
	return automation.Response{Error: &automation.Error{Code: code, Message: code}}
}
func automationResponse(data any, ready bool) automation.Response {
	b, err := json.Marshal(data)
	if err != nil || len(b) > automation.MaxResponse-256 {
		return automationError("projection_too_large")
	}
	sum := sha256.Sum256(b)
	return automation.Response{Data: b, Ready: ready, Key: hex.EncodeToString(sum[:])}
}

// The network goroutine never reads mutable application state. Pending callbacks
// expire without work; cancellation ends only observation, not an app job.
func (a *App) queryAutomation(ctx context.Context, req automation.Request) automation.Response {
	if err := automation.Validate(req); err != nil {
		return automationError("invalid_arguments")
	}
	if req.Method == "cli.object" {
		return a.queryObject(ctx, req)
	}
	if req.Local {
		var failure automation.Response
		failure = a.automationOnUI(ctx, func() automation.Response { return a.prepareLocalRequest(&req) })
		if failure.Error != nil {
			return failure
		}
	}
	if strings.HasPrefix(req.Method, "cli.ui.") {
		return a.queryCLIUI(ctx, req)
	}
	if req.Method == "cli.git.read" {
		return a.queryCLISource(ctx, req, automation.TodoRequest{})
	}
	if req.Method == "cli.todo.show" {
		if todo, _ := automation.DecodeTodoRequest(req); todo.WantsSource() {
			return a.queryCLISource(ctx, req, todo)
		}
	}
	if req.Method == "cli.todo.create" || req.Method == "cli.todo.update" {
		if todo, _ := automation.DecodeTodoRequest(req); todo.WantsExcerpt() {
			return a.queryCLICompositeExcerpt(ctx, req, todo)
		}
	}
	return a.automationOnUI(ctx, func() automation.Response { return a.readAutomation(req) })
}

func (a *App) automationOnUI(ctx context.Context, read func() automation.Response) automation.Response {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	result := make(chan automation.Response, 1)
	apply := func() {
		if ctx.Err() != nil {
			return
		}
		if a.closing || !a.prefs.AutomationEnabled {
			result <- automationError("access_disabled")
			return
		}
		result <- read()
	}
	if a.uiPost != nil {
		a.uiPost(apply)
	} else if a.win != nil {
		a.win.Update(apply)
	} else {
		return automationError("not_ready")
	}
	select {
	case v := <-result:
		return v
	case <-ctx.Done():
		return automationError("query_canceled")
	}
}

// Allowlist projections, deliberately independent of the broad internal ui.state
// and ui.result documents: no drafts, raw result Data, credentials or bodies.
func (a *App) readAutomation(req automation.Request) automation.Response {
	switch req.Method {
	case "cli.status", "cli.ai.register", "cli.ai.rename", "cli.todo.list", "cli.todo.show", "cli.todo.create", "cli.todo.reply", "cli.todo.update":
		return a.executeCLI(req)
	case "collaboration":
		return a.executeCollaborationAutomation(req)
	case "context":
		return a.readAutomationContext(req)
	case "state":
		v := a.UIState()
		tabs := []any{}
		pages := []any{}
		jobs := []any{}
		pageCount := 0
		for i, r := range v.Repositories {
			if i < 128 {
				tabs = append(tabs, map[string]any{"id": r.ID, "name": r.Name, "active": r.Active, "pageCount": len(r.Pages)})
			}
			if !r.Active {
				continue
			}
			pageCount = len(r.Pages)
			for j, p := range r.Pages {
				if j >= 64 {
					break
				}
				pages = append(pages, map[string]any{"id": p.ID, "kind": p.Kind, "title": p.Title, "active": p.Active, "commit": p.Commit, "file": p.File, "mode": p.DetailMode, "historyState": p.HistoryState, "detailState": p.DetailState, "fileState": p.FileState})
			}
		}
		jobCount := 0
		for _, j := range v.Jobs {
			if !j.Loading {
				continue
			}
			jobCount++
			if len(jobs) < 64 {
				jobs = append(jobs, map[string]any{"name": j.Name, "owner": j.Owner, "generation": j.Generation, "executionId": j.ExecutionID})
			}
		}
		return automationResponse(map[string]any{"version": 1, "appVersion": v.AppVersion, "build": v.Build, "token": v.Token, "activeRepository": v.ActiveRepository, "activePage": v.ActivePage, "repositories": tabs, "repositoriesOmitted": max(0, len(v.Repositories)-len(tabs)), "pages": pages, "pagesOmitted": max(0, pageCount-len(pages)), "jobs": jobs, "jobsOmitted": max(0, jobCount-len(jobs)), "readOnly": true}, true)
	case "commands":
		out := []any{}
		total := 0
		q := strings.ToLower(req.Query)
		for _, s := range a.UICommands() {
			if !strings.Contains(strings.ToLower(s.ID+" "+s.Title), q) {
				continue
			}
			total++
			if len(out) < 256 {
				out = append(out, map[string]any{"id": s.ID, "title": s.Title, "kind": s.Definition.Kind, "available": s.Disabled == "", "parameters": s.Parameters, "externalExecution": false})
			}
		}
		return automationResponse(map[string]any{"run": a.commandRun(), "commands": out, "total": total, "omitted": total - len(out), "readOnly": true}, true)
	case "result", "wait":
		if req.Run != a.commandRun() {
			return automationError("stale_run")
		}
		e := a.commands.executions[req.RequestID]
		if e == nil {
			return automationError("unknown_request")
		}
		r := executionResult(e)
		tasks := []any{}
		for i, t := range r.Tasks {
			if i >= 64 {
				break
			}
			tasks = append(tasks, map[string]any{"kind": t.Kind, "status": t.Status})
		}
		data := map[string]any{"run": req.Run, "requestId": r.RequestID, "commandId": r.CommandID, "status": r.Status, "actionId": r.ActionID, "parentRequestId": r.ParentRequestID, "rootRequestId": r.RootRequestID, "stepId": r.StepID, "tasks": tasks, "taskCount": len(r.Tasks) + r.OmittedTasks, "receiptCount": len(r.Receipts)}
		if r.Error != nil {
			data["errorCode"] = r.Error.Code
		}
		if seq, ok := r.Data.(UISequenceRun); ok {
			data["sequence"] = map[string]any{"mode": seq.Mode, "completed": seq.Completed, "total": seq.Total, "cause": seq.Cause}
		}
		return automationResponse(data, r.Status != "accepted")
	}
	return automationError("read_only")
}
func (a *App) resolveAutomationConfigure(args cmdexec.Args) (*auxiliaryIntent, error) {
	if args.Enabled == nil {
		return nil, fmt.Errorf("请指定启用状态")
	}
	candidate := a.prefs
	candidate.AutomationEnabled = *args.Enabled
	candidate.AutomationContentRead = *args.Enabled
	before := &feature.PanelSummary{Panel: "automation", Visible: a.prefs.AutomationEnabled, Key: cmdkernel.Key(struct{ Enabled, ContentRead bool }{a.prefs.AutomationEnabled, a.prefs.AutomationContentRead})}
	after := &feature.PanelSummary{Panel: "automation", Visible: candidate.AutomationEnabled, Key: cmdkernel.Key(struct{ Enabled, ContentRead bool }{candidate.AutomationEnabled, candidate.AutomationContentRead})}
	return &auxiliaryIntent{before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(before)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(after)}}, kind: "automation.configured", changed: true, persist: func() error { return a.persistPrefs(candidate) }, swap: func() { a.prefs = candidate; a.reconcileAutomation() }}, nil
}
