package app

import (
	"fmt"
	"slices"
	"strconv"
	"xggit/internal/feature/discussion"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/sourceread"
)

type cliMarkGroup struct {
	Number          uint64              `json:"number"`
	Revision        uint64              `json:"revision"`
	Actor           collaboration.Actor `json:"author"`
	Repository      string              `json:"repository"`
	Page            string              `json:"page"`
	Items           []cliMarkItem       `json:"items"`
	scene, document string
	pose            int
	grantRevision   uint64
}

type cliMarkItem struct {
	Number     uint64          `json:"number"`
	Target     cliUIViewTarget `json:"target"`
	Label      string          `json:"label,omitempty"`
	Visibility string          `json:"visibility"`
}

type cliMarkAdmission struct {
	actor collaboration.Actor
	group *cliMarkGroup
}

func (a *App) activeCLIMarks(s *session, p *page) []cliMarkGroup {
	if !a.prefs.AutomationEnabled || a.collaboration.store == nil || !a.foregroundPage(s, p) || len(a.automation.ui.marks) == 0 {
		return nil
	}
	var out []cliMarkGroup
	for _, group := range cliSortedMarks(a.automation.ui.marks) {
		if a.cliMarkMatches(group, s, p) && a.cliActorLive(group.Actor, group.Repository, group.grantRevision, false) {
			out = append(out, group)
		}
	}
	return out
}

func (a *App) cliMarkMatches(group cliMarkGroup, s *session, p *page) bool {
	return a.foregroundPage(s, p) && group.Page == p.id && group.scene == a.fileBodyScene(s, p) &&
		group.document == a.fileBodyDocumentIdentity(p) && group.pose == p.preview &&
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

func (a *App) cliMark(req automation.Request, r automation.UIRequest, g cliScope, actor collaboration.Actor) automation.Response {
	s, p := a.current(), (*page)(nil)
	if s != nil {
		p = s.current()
	}
	existing, ok := a.automation.ui.marks[r.Group]
	if r.Group != 0 {
		if !ok || !sameCLIActor(existing.Actor, actor) || !a.cliUIRepository(g, existing.Repository) {
			return automationError("not_found")
		}
		if req.Method == "cli.ui.mark.get" {
			return a.cliMarkProjection(existing, s, p)
		}
		if existing.Revision != r.Revision {
			return automationError("revision_conflict")
		}
	}
	if req.Method == "cli.ui.mark.clear" {
		return a.submitCLIMark("ui.mark.clear", cliMarkAdmission{actor: actor}, existing)
	}
	if p == nil || !a.cliUIRepository(g, a.collaborationSpace(s)) {
		return automationError("permission_denied")
	}
	if a.cliViewToken(s, p) != r.View {
		return automationError("view_changed")
	}
	if reason := a.cliMarkSetAvailability(s, p, true); reason != "available" {
		return automationError(reason)
	}
	if ok && !a.cliMarkMatches(existing, s, p) {
		return automationError("target_changed")
	}
	for _, group := range a.activeCLIMarks(s, p) {
		if !req.Local && sameCLIActor(group.Actor, actor) && group.Number != r.Group {
			return automationError("group_exists")
		}
	}
	reserveCount := 0
	if !ok {
		if len(a.activeCLIMarks(s, p)) >= 32 {
			return automationError("mark_limit_reached")
		}
		reserveCount++
	}
	group := cliMarkGroup{Number: r.Group, Revision: r.Revision + 1, Actor: actor, Repository: a.collaborationSpace(s),
		Page: p.id, grantRevision: g.Revision, scene: a.fileBodyScene(s, p), document: a.fileBodyDocumentIdentity(p), pose: p.preview}
	seen := map[uint64]bool{}
	for _, item := range r.Items {
		target, found := a.cliMarkTarget(req.Instance, group.Repository, r.View, p, item.At)
		if !found {
			return automationError("target_changed")
		}
		number := item.Number
		if number == 0 {
			reserveCount++
		} else if n := slices.IndexFunc(existing.Items, func(v cliMarkItem) bool { return v.Number == number && v.Target == target }); n < 0 || seen[number] {
			return automationError("target_changed")
		}
		seen[number] = true
		group.Items = append(group.Items, cliMarkItem{Number: number, Target: target, Label: item.Label})
	}
	if reserveCount != 0 {
		numbers, err := a.collaboration.store.ReserveMarkNumbers(reserveCount)
		if err != nil {
			return automationError("number_unavailable")
		}
		if group.Number == 0 {
			group.Number, numbers = numbers[0], numbers[1:]
		}
		for i := range group.Items {
			if group.Items[i].Number == 0 {
				group.Items[i].Number, numbers = numbers[0], numbers[1:]
			}
		}
	}
	return a.submitCLIMark("ui.mark.set", cliMarkAdmission{actor: actor, group: &group}, group)
}

func (a *App) submitCLIMark(id string, admitted cliMarkAdmission, group cliMarkGroup) automation.Response {
	args := cmdexec.Args{Target: strconv.FormatUint(group.Number, 10), Revision: strconv.FormatUint(group.Revision, 10)}
	a.automation.ui.markAdmission = &admitted
	defer func() { a.automation.ui.markAdmission = nil }()
	res := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "automation"})
	if res.Error != nil {
		return cliTodoFailure(cliTodoError(res.Error.Code, res.Error.Message))
	}
	if id == "ui.mark.clear" {
		return automationResponse(map[string]any{"schemaVersion": 1, "status": "cleared", "group": group.Number}, true)
	}
	s := a.current()
	return a.cliMarkProjection(group, s, s.current())
}

func (a *App) resolveCLIMark(id string, args cmdexec.Args) (*auxiliaryIntent, error) {
	admitted := a.automation.ui.markAdmission
	number, revision := cliMarkNumber(args.Target), cliMarkNumber(args.Revision)
	before, ok := a.automation.ui.marks[number]
	after := &feature.PanelSummary{Panel: "ai-marks", Selected: args.Target}
	v := &auxiliaryIntent{kind: "automation.marks.changed", changed: true, after: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(after)}}}
	if id == "ui.mark.set" {
		if admitted == nil || admitted.group == nil || admitted.group.Number != number || admitted.group.Revision != revision {
			return nil, fmt.Errorf("标记缺少已核验的 AI 目标")
		}
		after.Count, after.Visible = len(admitted.group.Items), true
		v.swap = func() {
			ui := &a.automation.ui
			if ui.marks == nil {
				ui.marks = map[uint64]cliMarkGroup{}
			}
			if !ok && len(ui.marks) >= 128 {
				for _, old := range cliSortedMarks(ui.marks) {
					if !a.cliMarkMatches(old, a.current(), a.current().current()) {
						delete(ui.marks, old.Number)
						break
					}
				}
			}
			ui.marks[number] = *admitted.group
		}
		v.validate = func() error {
			s := a.current()
			if s == nil || !a.cliMarkMatches(*admitted.group, s, s.current()) {
				return fmt.Errorf("标记目标已变化")
			}
			if !ok && len(a.activeCLIMarks(s, s.current())) >= 32 {
				return fmt.Errorf("当前页的标记已达上限")
			}
			return nil
		}
		return v, nil
	}
	if !ok || revision != before.Revision {
		return nil, fmt.Errorf("标记已变化，请重新查询")
	}
	if admitted != nil {
		if !sameCLIActor(before.Actor, admitted.actor) {
			return nil, fmt.Errorf("标记属于其他作者")
		}
	} else {
		s, p, err := a.commandOwnerPageByID(args, func(p *page) bool { return p != nil })
		if err != nil || !a.cliMarkMatches(before, s, p) || args.ProjectionToken != a.cliViewToken(s, p) {
			return nil, fmt.Errorf("标记原位置已变化")
		}
	}
	v.swap = func() { delete(a.automation.ui.marks, number) }
	return v, nil
}

func (a *App) cliMarkTarget(instance, repo, view string, p *page, ref string) (cliUIViewTarget, bool) {
	for _, region := range a.cliUIRegions(instance, repo, view, p) {
		if region.Ref == ref {
			return region, true
		}
	}
	if !a.prefs.AutomationContentRead || p.info.Hidden() {
		return cliUIViewTarget{}, false
	}
	s, err := a.cliGitReference(ref)
	if err != nil || s.repository != repo || !a.cliSourceBindingCurrent(repo, s.binding) {
		return cliUIViewTarget{}, false
	}
	if s.selectionDocument != "" {
		if s.selectionDocument == a.fileBodyDocumentIdentity(p) && s.selectionPose == p.preview {
			t := s.selectionTarget
			t.Ref = ref
			return t, true
		}
		return cliUIViewTarget{}, false
	}
	anchor := s.reference.Anchor
	if anchor.Kind != "line" || !fixedCLISource(anchor) {
		return cliUIViewTarget{}, false
	}
	t := p.readingOnSide(anchor.Side).cliTarget()
	t.Ref, t.Start, t.End = ref, anchor.Line, anchor.EndLine
	if t.Kind == "source" && p.sourceRev == anchor.OID && p.sourcePath == anchor.Path &&
		cliSourceLineHash(p.bodyDocumentValue().Values().Source, anchor.Line, anchor.EndLine) == anchor.Context {
		t.Side = "source"
		return t, true
	}
	if t.Kind == "diff" && anchor.Old == p.Comparison.Old && anchor.New == p.Comparison.New {
		fresh, err := collaborationLineAnchor(p, anchor.Side, anchor.Line, anchor.EndLine)
		if err == nil && discussion.SameAnchor(fresh, anchor) {
			return t, true
		}
	}
	return cliUIViewTarget{}, false
}

func (a *App) cliMarkProjection(group cliMarkGroup, s *session, p *page) automation.Response {
	group.Items = slices.Clone(group.Items)
	active := a.cliMarkMatches(group, s, p) && a.cliActorLive(group.Actor, group.Repository, group.grantRevision, false)
	for i := range group.Items {
		item := &group.Items[i]
		item.Visibility = "target_changed"
		if active && (item.Target.Start == 0 || a.prefs.AutomationContentRead) {
			item.Visibility = a.cliMarkVisibility(p, *item)
		}
	}
	if group.Actor.ClientID == collaboration.LocalCLI {
		return objectOK(objectData{"status": "current", "group": struct {
			cliMarkGroup
			GroupID uint64 `json:"groupId"`
		}{group, group.Number}})
	}
	return automationResponse(map[string]any{"schemaVersion": 1, "status": "current", "group": group}, true)
}

func cliSourceLineHash(text string, start, end int) string {
	return sourceread.LineFingerprint(text, start, end)
}

func sameCLIActor(a, b collaboration.Actor) bool { return a.ID == b.ID && a.ClientID == b.ClientID }
