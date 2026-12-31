package app

// Cross-feature coordination. Bind the published discussion snapshot to the caller and
// command route.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"

	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

// The service is borrowed during a single owner-thread callback. The next
// admission obtains fresh bindings, settings, permissions and discussion data.
func (a *App) cliReadAccess() cli.ReadAccess {
	return cli.ReadAccess{
		Store: a.collaboration.store, ContentRead: a.prefs.AutomationContentRead,
		Authorize: a.cliAccess, Current: func() (string, bool) {
			s := a.current()
			if s == nil {
				return "", false
			}
			return a.collaborationSpace(s), true
		},
		Sources: a.cliSources(),
	}
}

func (a *App) cliTodos() cli.Todos {
	return cli.Todos{
		ReadAccess: a.cliReadAccess(),
		Marks: func(repo string) cli.MarkPage {
			if s := a.current(); s != nil && a.collaborationSpace(s) == repo {
				return a.cliMarkPage(s, s.current())
			}
			return cli.MarkPage{}
		},
		Submit: a.submitCLITodo,
	}
}

func (a *App) executeCLITodo(instance string, req automation.Request) automation.Response {
	return a.cliTodos().Execute(instance, req)
}

func (a *App) submitCLITodo(actor collaboration.Actor, id string, command collaboration.Request) cmdexec.Result {
	caller, raw, err := discussion.PublicationRequest(actor, id, command)
	if err != nil {
		return cmdexec.Result{CommandID: id, Status: "rejected", Error: &cmdkernel.Error{Code: "invalid_arguments", Message: "无效的协作请求"}}
	}
	return a.ExecuteUICommand(authenticatedCommand(id, raw, caller))
}
