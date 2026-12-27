package app

// Cross-feature coordination. Admit requests on the CLI server and capture UI-thread facts.

import (
	"context"
	"path/filepath"
	"time"
	"xggit/internal/automation"
	"xggit/internal/feature/cli"
)

type automationRuntime struct {
	state         cli.State
	server        *automation.Server
	err           string
	sourceRefs    map[string]cli.SourceReference
	sourceOrder   []string
	selectionRefs map[string]string
	ui            cliUIRuntime
	objectOps     map[string]string
}

func automationDirectory() string { p, _ := filepath.Abs(filepath.Dir(prefPath())); return p }
func (a *App) automationState() cli.Status {
	instance, _ := a.cliInstance()
	markCount := 0
	if s := a.current(); s != nil && s.current() != nil {
		markCount = cli.MarkItemCount(a.activeCLIMarks(s, s.current()))
	}
	active, count := a.automation.server.UsageState()
	feedback, n := a.automation.server.FeedbackState()
	return cli.Status{ReportVisible: a.cliReportVisible(), FeedbackEnabled: a.prefs.CLIFeedback, FeedbackActive: feedback, FeedbackCount: n, UsageRecording: a.prefs.CLIUsageRecording, UsageActive: active, UsageCount: count, MarkCount: markCount, ContentRead: a.prefs.AutomationContentRead, ContextLimits: map[string]int{"lines": cli.ContextLines, "bytes": cli.ContextBytes},
		Enabled: a.prefs.AutomationEnabled, Running: a.automation.server != nil, ReadOnly: false, Error: a.automation.err,
		InstanceID: instance, RunID: a.commands.run, Protocol: automation.CLIProtocol, CLIPath: cliPath(), StateDirectory: automationDirectory()}
}

// UI-thread owned. Shutdown never waits for a queued UI callback.
func (a *App) reconcileAutomation() {
	if a.closing || !a.prefs.AutomationEnabled {
		a.automation.state = cli.State{}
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
		a.automation.state = a.automation.state.WithoutContent()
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
			return cli.Error("context_removed")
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
	a.automation.state = a.automation.state.WithReport(0)
	a.automation.err = ""
	if err := a.automation.server.ConfigureReports(a.prefs.CLIUsageRecording, a.prefs.CLIFeedback, false); err != nil {
		a.automation.err = a.tr("无法更新 CLI 使用记录状态")
	}
}

// The network goroutine never reads mutable application state. Pending callbacks
// expire without work; cancellation ends only observation, not an app job.
func (a *App) queryAutomation(ctx context.Context, req automation.Request) automation.Response {
	return automationRoutes.Query(ctx, a, req)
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
			result <- cli.Error("access_disabled")
			return
		}
		result <- read()
	}
	if a.uiPost != nil {
		a.uiPost(apply)
	} else if a.win != nil {
		a.win.Update(apply)
	} else {
		return cli.Error("not_ready")
	}
	select {
	case v := <-result:
		return v
	case <-ctx.Done():
		return cli.Error("query_canceled")
	}
}

// Allowlist projections, deliberately independent of the broad internal ui.state
// and ui.result documents: no drafts, raw result Data, credentials or bodies.
func (a *App) readAutomation(req automation.Request) automation.Response {
	return automationRoutes.Read(a, req)
}
