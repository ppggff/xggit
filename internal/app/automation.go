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
	state      cli.State
	server     *automation.Server
	err        string
	references cli.ReferenceBook
	ui         cli.Interaction[navigationFocus]
	objectOps  cli.ObjectLog
}

func automationDirectory() string { p, _ := filepath.Abs(filepath.Dir(prefPath())); return p }
func (a *App) automationState() cli.Status {
	instance, _ := a.cliInstance()
	markCount := 0
	if s := a.current(); s != nil && s.current() != nil {
		markCount = cli.MarkItemCount(a.activeCLIMarks(s, s.current()))
	}
	return cli.ServiceStatus(a.automation.server, cli.Settings{
		Enabled: a.prefs.AutomationEnabled, ContentRead: a.prefs.AutomationContentRead, Usage: a.prefs.CLIUsageRecording, Feedback: a.prefs.CLIFeedback,
	}, cli.RunStatus{Instance: instance, Run: a.commands.run, Directory: automationDirectory(), Error: a.automation.err,
		MarkCount: markCount, ReportVisible: a.cliReportVisible()})
}

// UI-thread owned. Shutdown never waits for a queued UI callback.
func (a *App) reconcileAutomation() {
	plan := cli.PlanListener(a.closing, a.prefs.AutomationEnabled, a.prefs.AutomationContentRead, a.automation.server != nil,
		a.win != nil || a.uiPost != nil, a.resume != nil && a.resume.blocked)
	if plan.Stop {
		a.automation.state = cli.State{}
		a.automation.server.Close()
		a.automation.server = nil
		a.automation.references = cli.ReferenceBook{}
		a.automation.ui.Reset()
		a.automation.objectOps = cli.ObjectLog{}
		a.automation.err = ""
		if plan.ClearDiscovery {
			automation.ClearDiscovery(automationDirectory())
		}
		return
	}
	if plan.DropContent {
		a.automation.state = a.automation.state.WithoutContent()
	}
	if plan.Sync {
		a.syncCLIUsage()
		return
	}
	if plan.Blocked {
		a.automation.err = a.tr("会话状态存储不可用")
	}
	if !plan.Start {
		return
	}
	instance, err := a.cliInstance()
	if err != nil {
		a.automation.err = err.Error()
		return
	}
	server, err := automation.StartCLI(automationDirectory(), instance, a.commandRun(), cli.LocalHandler(a.queryAutomation))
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
	return automationRoutes.Query(ctx, cliService{window: a}, req)
}

func (port cliService) automationOnUI(ctx context.Context, read func() automation.Response) automation.Response {
	a := port.window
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
	return automationRoutes.Read(cliService{window: a}, req)
}
