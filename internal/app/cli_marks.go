package app

// Cross-feature coordination. Resolve mark targets against the current document and author.

import (
	"slices"
	"strconv"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"
)

func (a *App) activeCLIMarks(s *session, p *page) []cli.MarkGroup {
	if !a.prefs.AutomationEnabled || a.collaboration.store == nil || !a.foregroundPage(s, p) {
		return nil
	}
	var out []cli.MarkGroup
	for _, group := range a.automation.state.Groups() {
		if a.cliMarkMatches(group, s, p) && a.cliActorLive(group.Actor, group.Repository, group.GrantRevision, false) {
			out = append(out, group)
		}
	}
	return out
}

func (a *App) cliMarkMatches(group cli.MarkGroup, s *session, p *page) bool {
	return a.foregroundPage(s, p) && group.Page == p.id && group.Scene == a.fileBodyScene(s, p) &&
		group.Document == a.fileBodyDocumentIdentity(p) && group.Pose == p.preview &&
		group.Repository == a.collaborationSpace(s) && !a.workspaceModalOpen() && contextPageReady(p)
}

func (a *App) cliMarkSetAvailability(s *session, p *page, registered bool) string {
	if !registered {
		return "author_required"
	}
	if s == nil || s.unavailable.Present() || !contextPageReady(p) || a.workspaceModalOpen() {
		return "view_not_ready"
	}
	return "available"
}

func (a *App) cliMark(req automation.Request, r automation.UIRequest, g cli.Scope, actor collaboration.Actor) automation.Response {
	s, p := a.current(), (*page)(nil)
	if s != nil {
		p = s.current()
	}
	existing, ok := a.automation.state.Mark(r.Group)
	if r.Group != 0 {
		if !ok || !cli.SameActor(existing.Actor, actor) || !a.cliUIRepository(g, existing.Repository) {
			return cli.Error("not_found")
		}
		if req.Method == "cli.ui.mark.get" {
			return a.cliMarkProjection(existing, s, p)
		}
		if existing.Revision != r.Revision {
			return cli.Error("revision_conflict")
		}
	}
	if req.Method == "cli.ui.mark.clear" {
		return a.submitCLIMark("ui.mark.clear", cli.Admission{Actor: actor}, existing)
	}
	if p == nil || !a.cliUIRepository(g, a.collaborationSpace(s)) {
		return cli.Error("permission_denied")
	}
	if a.cliViewToken(s, p) != r.View {
		return cli.Error("view_changed")
	}
	if reason := a.cliMarkSetAvailability(s, p, true); reason != "available" {
		return cli.Error(reason)
	}
	if ok && !a.cliMarkMatches(existing, s, p) {
		return cli.Error("target_changed")
	}
	group := cli.MarkGroup{Number: r.Group, Revision: r.Revision + 1, Actor: actor, Repository: a.collaborationSpace(s),
		Page: p.id, GrantRevision: g.Revision(), Scene: a.fileBodyScene(s, p), Document: a.fileBodyDocumentIdentity(p), Pose: p.preview}
	next, failure := cli.BuildGroup(group, existing, ok, req.Local, r.Items,
		func() []cli.MarkGroup { return a.activeCLIMarks(s, p) },
		func(ref string) (cli.ViewTarget, bool) {
			return a.cliMarkTarget(req.Instance, group.Repository, r.View, p, ref)
		},
		a.collaboration.store.ReserveMarkNumbers)
	if failure != "" {
		return cli.Error(failure)
	}
	group = next
	return a.submitCLIMark("ui.mark.set", cli.Admission{Actor: actor, Group: &group}, group)
}

func (a *App) submitCLIMark(id string, admitted cli.Admission, group cli.MarkGroup) automation.Response {
	args := markInput{Target: strconv.FormatUint(group.Number, 10), Revision: strconv.FormatUint(group.Revision, 10)}
	a.automation.ui.markAdmission = &admitted
	defer func() { a.automation.ui.markAdmission = nil }()
	res := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "automation"})
	if res.Error != nil {
		return cli.TodoFailure(cli.TodoError(res.Error.Code, res.Error.Message))
	}
	if id == "ui.mark.clear" {
		return cli.Response(map[string]any{"schemaVersion": 1, "status": "cleared", "group": group.Number}, true)
	}
	s := a.current()
	return a.cliMarkProjection(group, s, s.current())
}

func (a *App) cliMarkTarget(instance, repo, view string, p *page, ref string) (cli.ViewTarget, bool) {
	for _, region := range a.cliUIRegions(instance, repo, view, p) {
		if region.Ref == ref {
			return region, true
		}
	}
	if !a.prefs.AutomationContentRead || p.info.Hidden() {
		return cli.ViewTarget{}, false
	}
	s, err := a.automation.references.Reference(ref)
	if err != nil || s.Repository != repo || !a.cliSources().Current(repo, s.Binding) {
		return cli.ViewTarget{}, false
	}
	if s.SelectionDocument != "" {
		if s.SelectionDocument == a.fileBodyDocumentIdentity(p) && s.SelectionPose == p.preview {
			t := s.SelectionTarget
			t.Ref = ref
			return t, true
		}
		return cli.ViewTarget{}, false
	}
	anchor := s.Reference.Anchor
	if anchor.Kind != "line" || !cli.FixedSource(anchor) {
		return cli.ViewTarget{}, false
	}
	t := p.readingOnSide(anchor.Side).cliTarget()
	t.Ref, t.Start, t.End = ref, anchor.Line, anchor.EndLine
	if t.Kind == "source" && p.sourceRev == anchor.OID && p.sourcePath == anchor.Path &&
		cli.LineHash(p.bodyDocumentValue().Values().Source, anchor.Line, anchor.EndLine) == anchor.Context {
		t.Side = "source"
		return t, true
	}
	if t.Kind == "diff" && anchor.Old == p.Comparison.Old && anchor.New == p.Comparison.New {
		fresh, err := collaborationLineAnchor(p, anchor.Side, anchor.Line, anchor.EndLine)
		if err == nil && discussion.SameAnchor(fresh, anchor) {
			return t, true
		}
	}
	return cli.ViewTarget{}, false
}

func (a *App) cliMarkProjection(group cli.MarkGroup, s *session, p *page) automation.Response {
	group.Items = slices.Clone(group.Items)
	active := a.cliMarkMatches(group, s, p) && a.cliActorLive(group.Actor, group.Repository, group.GrantRevision, false)
	for i := range group.Items {
		item := &group.Items[i]
		item.Visibility = "target_changed"
		if active && (item.Target.Start == 0 || a.prefs.AutomationContentRead) {
			item.Visibility = a.cliMarkVisibility(p, *item)
		}
	}
	if group.Actor.ClientID == collaboration.LocalCLI {
		return cli.ObjectOK(cli.Data{"status": "current", "group": struct {
			cli.MarkGroup
			GroupID uint64 `json:"groupId"`
		}{group, group.Number}})
	}
	return cli.Response(map[string]any{"schemaVersion": 1, "status": "current", "group": group}, true)
}

type markInput struct {
	cmdexec.Empty
	Target   string `json:"target,omitempty"`
	Revision string `json:"revision,omitempty"`
}
