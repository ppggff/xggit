package app

// Cross-feature coordination. Resolve mark targets against the current document and author.

import (
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"
	"xggit/internal/filebodyview"
)

func (a *App) activeCLIMarks(s *session, p *page) []cli.MarkGroup {
	return cli.ActiveMarks(a.automation.state, a.prefs.AutomationEnabled, a.collaboration.store != nil, a.foregroundPage(s, p),
		func(g cli.MarkGroup) bool { return a.cliMarkMatches(g, s, p) }, a.cliActorLive)
}

func (a *App) cliMarkMatches(group cli.MarkGroup, s *session, p *page) bool {
	if !a.foregroundPage(s, p) {
		return false
	}
	return group.Matches(p.ID(), p.Preview(), func() string { return a.fileBodyScene(s, p) }, func() string { return a.fileBodyDocumentIdentity(p) },
		func() string { return a.collaborationSpace(s) }, a.workspaceModalOpen, func() bool { return contextPageReady(p) })
}

func (a *App) cliMarkSetAvailability(s *session, p *page, registered bool) string {
	return cli.MarkAvailability(registered, s != nil && !s.unavailable.Present(), func() bool { return contextPageReady(p) }, a.workspaceModalOpen)
}

func (a *App) cliMark(req automation.Request, r automation.UIRequest, g cli.Scope, actor collaboration.Actor) automation.Response {
	s, p := a.current(), (*page)(nil)
	if s != nil {
		p = s.current()
	}
	plan, failure := cli.PlanMark(req, r, actor, g.Revision(), a.automation.state, cli.MarkAccess{
		Allowed: func(repo string) bool { return a.cliUIRepository(g, repo) },
		Current: func() (string, bool) {
			if p == nil {
				return "", false
			}
			return a.collaborationSpace(s), true
		},
		View:         func() string { return a.cliViewToken(s, p) },
		Availability: func() string { return a.cliMarkSetAvailability(s, p, true) },
		Matches:      func(existing cli.MarkGroup) bool { return a.cliMarkMatches(existing, s, p) },
		Location: func() cli.MarkLocation {
			return cli.MarkLocation{Page: p.ID(), Scene: a.fileBodyScene(s, p), Document: a.fileBodyDocumentIdentity(p), Pose: p.Preview()}
		},
		Active: func() []cli.MarkGroup { return a.activeCLIMarks(s, p) },
		Resolve: func(repo, ref string) (cli.ViewTarget, bool) {
			return a.cliMarkTarget(req.Instance, repo, r.View, p, ref)
		},
		Reserve: func(n int) ([]uint64, error) { return a.collaboration.store.ReserveMarkNumbers(n) },
	})
	if failure != "" {
		return cli.Error(failure)
	}
	if plan.Command == "" {
		return a.cliMarkProjection(plan.Group, s, p)
	}
	return a.submitCLIMark(plan)
}

func (a *App) submitCLIMark(plan cli.MarkPlan) automation.Response {
	a.automation.ui.markAdmission = &plan.Admission
	defer func() { a.automation.ui.markAdmission = nil }()
	res := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: plan.Command, Arguments: plan.Arguments(), Source: "automation"})
	return plan.Result(res, func(group cli.MarkGroup) automation.Response {
		s := a.current()
		return a.cliMarkProjection(group, s, s.current())
	})
}

func (a *App) cliMarkTarget(instance, repo, view string, p *page, ref string) (cli.ViewTarget, bool) {
	return a.automation.references.MarkTarget(repo, ref, cli.MarkReading{
		Regions: a.cliUIRegions(instance, repo, view, p), ContentRead: a.prefs.AutomationContentRead, Hidden: p.info.Hidden(),
		Document: func() string { return a.fileBodyDocumentIdentity(p) }, Pose: p.Preview(),
		Current:  func(repo string, binding cli.SourceBinding) bool { return a.cliSources().Current(repo, binding) },
		Target:   func(side string) cli.ViewTarget { return p.readingOnSide(side).ViewTarget },
		Revision: p.SourceRevision(), Path: p.SourcePath(), Old: p.Comparison().Old, New: p.Comparison().New,
		Text: func() string { return p.bodyDocumentValue().Values().Source },
		SameLine: func(anchor collaboration.Anchor) bool {
			fresh, err := collaborationLineAnchor(p, anchor.Side, anchor.Line, anchor.EndLine)
			return err == nil && discussion.SameAnchor(fresh, anchor)
		},
	})
}

func (a *App) cliMarkProjection(group cli.MarkGroup, s *session, p *page) automation.Response {
	return group.Projection(a.cliMarkMatches(group, s, p), a.prefs.AutomationContentRead, a.cliActorLive, func() []filebodyview.MarkStatus {
		if native, ok := p.fileBodyComponentPose(); ok {
			return native.MarkVisibility
		}
		return nil
	})
}
