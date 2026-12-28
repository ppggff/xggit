package app

// Registration. Bind the allowlisted CLI readers to UI-thread and background services.

import (
	"xggit/internal/feature/cli"
)

var automationRoutes cli.Dispatcher[*App]

var automationUI cli.UIRoutes[*App, cli.Scope]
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

	automationUI = cli.RegisterUI(cli.UIHandlers[*App, cli.Scope]{
		State: (*App).cliUIState, Find: (*App).cliUIFind, FindResult: (*App).cliUIFindResult,
		Show: (*App).cliShow, Result: (*App).cliShowResult, Mark: (*App).cliMark,
	})
	automationRoutes = cli.NewDispatcher(cli.Ports[*App]{
		OnUI: (*App).automationOnUI, Local: (*App).prepareLocalRequest,
		Object: (*App).queryObject, UI: (*App).queryCLIUI, Source: (*App).queryCLISource, Excerpt: (*App).queryCLICompositeExcerpt,
		CLI: (*App).executeCLI, Collaboration: (*App).executeCollaborationAutomation, Context: (*App).readAutomationContext,
		State: (*App).publicState, Commands: (*App).publicCommands, Result: (*App).publicResult,
	})
}
