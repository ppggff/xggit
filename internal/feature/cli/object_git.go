package cli

import (
	"strings"
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/gitread"
)

// The range is captured from the applied main history, never from an
// in-progress filter draft. The worker receives no live tab positions.
func (s Sources) PlanGit(r automation.ObjectRequest, t address.Address, repo WindowRepository, empty Traversal,
	bind func(gitread.Executor) (*gitread.Binding, error), view func() string, scope func(applied bool) Traversal) (*GitPlan, automation.Response) {
	b, err := s.At(repo.ID, repo.Source, repo.Location)
	if err != nil {
		return nil, TodoFailure(err)
	}
	if b.Ref.SourceID != repo.Source || b.Location != repo.Location {
		return nil, Error("source_changed")
	}
	runner, err := bind(b.Executor)
	if err != nil {
		return nil, Failure("source_unavailable", err)
	}
	p := &GitPlan{Request: r, Target: t, Repo: repo.Repository, Binding: b, Runner: runner, History: empty}
	if repo.tab.HasPage {
		p.View = view()
	}
	if t.Path == "commits" {
		p.History = scope(t.Get("unfiltered") == "" && repo.Opened)
	}
	return p, automation.Response{}
}

type GitDelivery struct {
	Sources Sources
	Check   func(automation.ObjectRequest) *automation.Response
	Current func() (view, repo, page string)
	UI      func(automation.Request, automation.UIRequest) automation.Response
	Submit  SubmitObject
	Open    func(automation.Request, string) automation.Response
}

func (b *ReferenceBook) FinishGit(req automation.Request, p *GitPlan, data Data, h GitDelivery) automation.Response {
	if !h.Sources.Current(p.Repo.ID, p.Binding) {
		return Error("source_changed")
	}
	if p.Root != nil {
		data["sourceRef"] = b.Remember(req.Instance, p.Repo.ID, p.Binding, p.Root)
	}
	if p.Request.Action != "open" && p.Request.Action != "mark" {
		return ObjectOK(data)
	}
	if failure := h.Check(p.Request); failure != nil {
		return *failure
	}
	view, repo, page := h.Current()
	if view != p.View || repo != p.Repo.ID {
		return Error("view_changed")
	}
	if p.Request.Action == "mark" {
		ref, _ := data["sourceRef"].(string)
		if ref == "" {
			return Error("target_unavailable")
		}
		req.Method = "cli.ui.mark.set"
		return h.UI(req, automation.UIRequest{View: p.View, Items: []automation.UIMarkItem{{At: ref, Label: p.Request.Label}}})
	}
	target := p.Target
	args := ObjectInput{Page: page, Repository: p.Repo.Source}
	if strings.HasPrefix(target.Path, "commit/") {
		args.Target = strings.TrimPrefix(target.Path, "commit/")
		return h.Submit("history.locate", args, target.String())
	}
	if strings.HasPrefix(target.Path, "blame/") {
		args.Path = strings.TrimPrefix(target.Path, "blame/")
		args.Revision = target.Get("rev")
		return h.Submit("file.blame", args, target.String())
	}
	if p.Source == nil {
		return Error("target_unavailable")
	}
	ref := b.Remember(req.Instance, p.Repo.ID, p.Binding, p.Source)
	return h.Open(req, ref)
}
