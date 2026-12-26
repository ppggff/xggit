// Cross-feature coordination. Detach a Git read from its window and recheck the source before publishing.
package app

import (
	"xggit/internal/feature/cli"

	"strings"

	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"

	"xggit/internal/feature/history"
)

func (a *App) planObjectGit(r automation.ObjectRequest, t address.Address, repo objectRepo) (*cli.GitPlan, automation.Response) {
	b, err := a.cliBindingAt(repo.ID, repo.Source, repo.Location)
	if err != nil {
		return nil, cli.TodoFailure(err)
	}
	if b.Ref.SourceID != repo.Source || b.Location != repo.Location {
		return nil, cli.Error("source_changed")
	}
	runner, err := a.newExecutionBinding(b.Executor)
	if err != nil {
		return nil, cli.Failure("source_unavailable", err)
	}
	p := &cli.GitPlan{Request: r, Target: t, Repo: repo.Repository, Binding: b, Runner: runner, History: history.Range{}}
	if s := repo.session; s != nil && s.current() != nil {
		p.View = a.cliViewToken(s, s.current())
	}
	if t.Path == "commits" {
		p.History = historyRange{history.AllReferences()}
		if s := repo.session; t.Get("unfiltered") == "" && s != nil && s.pages.Len() > 0 {
			p.History = s.pages.At(0).appliedHistoryRange()
		}
	}
	return p, automation.Response{}
}

func (a *App) finishObjectGit(req automation.Request, p *cli.GitPlan, data cli.Data) automation.Response {
	if !a.cliSourceBindingCurrent(p.Repo.ID, p.Binding) {
		return cli.Error("source_changed")
	}
	plan := cliSourcePlan{repository: p.Repo.ID, binding: p.Binding}
	if p.Root != nil {
		data["sourceRef"] = a.rememberCLISource(req.Instance, plan, p.Root)
	}
	if p.Request.Action != "open" && p.Request.Action != "mark" {
		return cli.ObjectOK(data)
	}
	if failure := a.checkObjectView(p.Request); failure != nil {
		return *failure
	}
	s := a.current()
	if a.cliViewToken(s, s.current()) != p.View || a.collaborationSpace(s) != p.Repo.ID {
		return cli.Error("view_changed")
	}
	if p.Request.Action == "mark" {
		ref, _ := data["sourceRef"].(string)
		if ref == "" {
			return cli.Error("target_unavailable")
		}
		req.Method = "cli.ui.mark.set"
		return a.executeCLIUI(req, automation.UIRequest{View: p.View, Items: []automation.UIMarkItem{{At: ref, Label: p.Request.Label}}})
	}
	target := p.Target
	args := cmdexec.Args{Page: s.current().id, Repository: p.Repo.Source}
	if strings.HasPrefix(target.Path, "commit/") {
		args.Target = strings.TrimPrefix(target.Path, "commit/")
		return a.submitObject("history.locate", args, target.String())
	}
	if strings.HasPrefix(target.Path, "blame/") {
		args.Path = strings.TrimPrefix(target.Path, "blame/")
		args.Revision = target.Get("rev")
		return a.submitObject("file.blame", args, target.String())
	}
	if p.Source == nil {
		return cli.Error("target_unavailable")
	}
	ref := a.rememberCLISource(req.Instance, cliSourcePlan{repository: p.Repo.ID, binding: p.Binding}, p.Source)
	return a.openObjectRef(req, ref)
}
