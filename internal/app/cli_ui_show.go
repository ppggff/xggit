package app

// Cross-feature coordination. Prepare and install a guarded navigation to a source or
// discussion.

import (
	"context"
	"path"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/pages"

	"xggit/internal/automation"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func (a *App) cliShowAvailability(g cli.Scope, registered bool) string {
	return g.ShowAvailability(registered, a.workspaceModalOpen)
}

func (a *App) cliShow(req automation.Request, r automation.UIRequest, g cli.Scope, actor collaboration.Actor) automation.Response {
	s, p, _ := a.cliUIPage(g, "")
	if p == nil {
		return cli.Error("permission_denied")
	}
	plan, failure := a.cliReadAccess().PlanShow(req, r, g, actor, a.collaborationSpace(s), func() string { return a.cliViewToken(s, p) }, a.workspaceModalOpen,
		func(repo, ref string) (cli.ViewTarget, bool) {
			return a.cliMarkTarget(req.Instance, repo, r.View, p, ref)
		})
	if failure.Error != nil {
		return failure
	}
	a.automation.ui.showAdmission = plan
	defer func() { a.automation.ui.showAdmission = nil }()
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: "ui.show", Source: "automation", Arguments: plan.Arguments(a.repositoryCommandKey(s), p.ID())})
	ops, failure := a.automation.ui.operations.Record(result)
	if failure.Error != nil {
		return failure
	}
	a.automation.ui.operations = ops
	return a.cliShowResult(result.RequestID, g, actor)
}

func (a *App) cliShowResult(id string, g cli.Scope, actor collaboration.Actor) automation.Response {
	return a.automation.ui.operations.Result(id, func(id string) *cli.ShowTicket {
		if e := a.commands.Execution(id); e != nil {
			if plan := lifecycleOf(e); plan != nil {
				return plan.cliShow
			}
		}
		return nil
	}, g, actor, a.prefs.AutomationContentRead, func(repo string) bool { return a.cliUIRepository(g, repo) }, a.UICommandResult, func() cli.ShowPage {
		here := cli.ShowPage{State: a.objectCurrent()}
		if s := a.current(); s != nil && s.current() != nil {
			p := s.current()
			here.Page, here.Source = p.ID(), p.Preview() == 1 && p.hasSource()
			here.Rows = func(side string) []int { return objectViewportRows(p, side) }
		}
		return here
	})
}

func (a *App) prepareShowIntent(command string, s *session, p *page, d *cli.ShowTicket) (*readLifecycleIntent, error) {
	if err := a.handoffCollaborationInput(s, p); err != nil {
		return nil, err
	}
	guard := a.historyOwnerGuard(s, p)
	v := &readLifecycleIntent{operation: readValue((*App).applyCLIShow), id: command, route: command, cliShow: d, owner: s, origin: p,
		focus: p, activate: true, guard: guard, originGuard: guard, startFocus: a.navigationFocus(), location: p.repo.Location(),
		state: feature.LifecycleSummary{Operation: command, Phase: "requested", Location: p.repo.Location()}}
	if executor, needed := d.Executor(); needed {
		binding, err := a.newExecutionBinding(executor)
		if err != nil {
			return nil, err
		}
		v.binding = binding
	}
	return v, nil
}

func (a *App) cliShowCurrent(v *readLifecycleIntent) bool {
	s, p, d := v.owner, v.origin, v.cliShow
	return v.fence.current(a, s, p) && d.Current(a.cliViewToken(s, p), a.prefs.AutomationEnabled, a.prefs.AutomationContentRead, a.cliActorLive,
		func(repo string, b cli.SourceBinding) bool { return a.cliSources().Current(repo, b) }, a.todoItemDestinationCurrent)
}

func (a *App) applyCLIShow(v *readLifecycleIntent) error {
	s, p, d := v.owner, v.origin, v.cliShow
	if !a.cliShowCurrent(v) {
		return &feature.Rejection{Code: "view_changed", Message: "前台现场已变化"}
	}
	a.automation.ui.steering++
	v.cliShow = d.WithView(a.cliViewToken(s, p))
	route, err := v.cliShow.Begin(p.Kind() == pagekind.Todo)
	if err != nil {
		return err
	}
	if route.Todo {
		dest, err := a.openTodoPageDestination(s, p, route.Entry, route.Reuse, route.Comment)
		if err != nil {
			return err
		}
		if dest.Kind() == pagekind.Todo {
			v.cliShow = v.cliShow.ArrivedAtEntry(dest.ID(), dest.todoListValue().Selected, a.foregroundPage(s, dest))
		}
		return nil
	}
	if route.Line.Start > 0 {
		return a.revealCLILine(v, route.Line)
	}
	e, parent := a.commands.active, a.commands.activeTask
	reader := a.fileReader()
	admitted := route.Read
	a.runTask(e, parent, p.sourceReadSlot(), admitted.Location(), "cli-show-source",
		taskResources{binding: v.binding}, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
			snapshot, err := readCLIShow(ctx, reader, v.binding, admitted)
			sourceErr, precise := err.(*automation.Error)
			if err != nil && !precise {
				return nil, err
			}
			return func() {
				if failure := cli.SettleShow(a.cliShowCurrent(v), sourceErr, a.tr); failure != nil {
					v.cliShow = v.cliShow.Rejected(failure.Code)
					e.Fail(failure.Code, failure.Message)
					return
				}
				if err := a.handoffCollaborationInput(s, p); err != nil {
					e.Fail("input_pending", a.tr("输入尚未交接"))
					return
				}
				a.installCLIShow(v, snapshot)
			}, nil
		})
	return nil
}

func (a *App) revealCLILine(v *readLifecycleIntent, target cli.ViewTarget) error {
	if a.activateReadingTarget(v, v.origin, target.Side, target.Start) {
		v.cliShow = v.cliShow.Arrived(v.origin.ID())
	}
	return nil
}

type cliShowSnapshot struct {
	pages.Load
	cli.ShowArrival
}

func readCLIShow(ctx context.Context, reader filecontent.Reader, binding *gitread.Binding, d cli.ShowRead) (cliShowSnapshot, error) {
	var v cliShowSnapshot
	var err error
	v.ShowArrival, err = d.ReadShow(ctx, binding, func(ctx context.Context, repo *gitread.Repo, load cli.ShowLoad) (*filecontent.Content, int, error) {
		v.Load = pages.Load{ReadingTarget: load.Target, Commit: load.Commit}
		if load.OldSide {
			v.Load.SelectSide(1)
		}
		err := v.Load.Prepare(ctx, readingSources(reader), repo, pages.LoadPolicy{ListOnly: load.ListOnly, File: load.File, SourceVersion: load.Version})
		return v.Content, v.Mode, err
	})
	return v, err
}

func (a *App) installCLIShow(plan *readLifecycleIntent, v cliShowSnapshot) {
	title := a.tr("代码位置")
	if v.SinglePath != "" {
		title = path.Base(v.SinglePath)
	}
	p := newReadingPage(v.Repo, title, v.Load)
	restorePageSidebar(p, capturePageSidebar(plan.origin))
	p.markPrimaryReady()
	p.installBodyState(p.fileBody.WithFull(v.Line > 0))
	a.openPreparedReading(plan, p, v.Content, v.ShowArrival.Side, v.Line)
}
