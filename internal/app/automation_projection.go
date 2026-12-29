package app

// Cross-feature coordination. Select the public summaries from the installed UI and original
// execution.

import (
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/cli"
)

type publicSnapshot struct{ value *UIStateSnapshot }

func (s publicSnapshot) Header() cli.Header {
	v := s.value
	return cli.Header{AppVersion: v.AppVersion, Build: v.Build, Token: v.Token, ActiveRepository: v.ActiveRepository, ActivePage: v.ActivePage, Repositories: len(v.Repositories), Jobs: len(v.Jobs)}
}
func (s publicSnapshot) Repository(i int) cli.Tab {
	r := &s.value.Repositories[i]
	return cli.Tab{ID: r.ID, Name: r.Name, Active: r.Active, Pages: len(r.Pages)}
}
func (s publicSnapshot) Page(i, j int) cli.Page {
	p := &s.value.Repositories[i].Pages[j]
	return cli.Page{ID: p.ID, Kind: p.Kind, Title: p.Title, Active: p.Active, Commit: p.Commit, File: p.File, DetailMode: p.DetailMode, HistoryState: p.HistoryState, DetailState: p.DetailState, FileState: p.FileState}
}
func (s publicSnapshot) Job(i int) cli.Job {
	j := &s.value.Jobs[i]
	return cli.Job{Name: j.Name, Owner: j.Owner, ExecutionID: j.ExecutionID, Generation: j.Generation, Loading: j.Loading}
}
func (port cliService) publicState(_ automation.Request) automation.Response {
	a := port.window
	v := a.UIState()
	return cli.ProjectState(publicSnapshot{&v})
}
func (port cliService) publicCommands(req automation.Request) automation.Response {
	a := port.window
	commands := a.UICommands()
	list := make([]cli.Command, len(commands))
	for i, s := range commands {
		list[i] = cli.Command{ID: s.ID, Title: s.Title, Kind: s.Definition.Kind, Disabled: s.Disabled, Parameters: s.Parameters}
	}
	return cli.ProjectCommands(a.commandRun(), req.Query, list)
}
func (port cliService) publicResult(req automation.Request) automation.Response {
	a := port.window
	return cli.PublicResult(req, a.commandRun(), func(id string) (cmdexec.Result, bool) {
		e := a.commands.Execution(id)
		if e == nil {
			return cmdexec.Result{}, false
		}
		return executionResult(e), true
	}, func(data any) *cli.SequenceProgress {
		if seq, ok := data.(UISequenceRun); ok {
			return &cli.SequenceProgress{Mode: seq.Mode, Completed: seq.Completed, Total: seq.Total, Cause: seq.Cause}
		}
		return nil
	})
}
