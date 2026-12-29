package app

// Registration. Bind the allowlisted CLI readers to UI-thread and background services.

import (
	"xggit/internal/feature/cli"
)

// Dispatch passes only opaque receivers to the registered method
// expressions. Neither port embeds App or has any exported methods. A
// handler cannot use type assertions to acquire other window operations.
type cliService struct{ window *App }
type cliViewPort struct{ window *App }

var automationRoutes cli.Dispatcher[cliService]

var automationUI cli.UIRoutes[cliViewPort, cli.Scope]
var cliViewSummaries cli.Table[cliViewFrame]

func init() {
	cliViewSummaries = cli.Register(
		cli.Entry[cliViewFrame]{Owner: "identity", Fill: cliViewIdentity},
		cli.Entry[cliViewFrame]{Owner: "reading", Fill: cliViewReading},
		cli.Entry[cliViewFrame]{Owner: "discussion", Fill: cliViewDiscussion},
		cli.Entry[cliViewFrame]{Owner: "status", Fill: cliViewStatus},
		cli.Entry[cliViewFrame]{Owner: "selection", Fill: cliViewSelection},
		cli.Entry[cliViewFrame]{Owner: "panels", Fill: cliViewPanels},
		cli.Entry[cliViewFrame]{Owner: "focus", Fill: cliViewFocus},
		cli.Entry[cliViewFrame]{Owner: "jobs", Fill: cliViewJobs},
		cli.Entry[cliViewFrame]{Owner: "actions", Fill: cliViewActions},
		cli.Entry[cliViewFrame]{Owner: "search", Fill: cliViewSearch},
		cli.Entry[cliViewFrame]{Owner: "marks", Fill: cliViewMarks},
	)

	automationUI = cli.RegisterUI(cli.UIHandlers[cliViewPort, cli.Scope]{
		State: cliViewPort.cliUIState, Find: cliViewPort.cliUIFind, FindResult: cliViewPort.cliUIFindResult,
		Show: cliViewPort.cliShow, Result: cliViewPort.cliShowResult, Mark: cliViewPort.cliMark,
	})
	automationRoutes = cli.NewDispatcher(cli.Ports[cliService]{
		OnUI: cliService.automationOnUI, Local: cliService.prepareLocalRequest,
		Object: cliService.queryObject, UI: cliService.queryCLIUI, Source: cliService.queryCLISource, Excerpt: cliService.queryCLICompositeExcerpt,
		CLI: cliService.executeCLI, Collaboration: cliService.executeCollaborationAutomation, Context: cliService.readAutomationContext,
		State: cliService.publicState, Commands: cliService.publicCommands, Result: cliService.publicResult,
	})
}
