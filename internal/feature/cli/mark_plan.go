package cli

import (
	"encoding/json"
	"strconv"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
)

type ActorCheck func(collaboration.Actor, string, uint64, bool) bool

func (group MarkGroup) live(check ActorCheck) bool {
	return check(group.Actor, group.Repository, group.GrantRevision, false)
}

// Filter the detached groups in number order. An empty or disabled window
// does not read the current document or resolve any author.
func ActiveMarks(state State, enabled, store, foreground bool, matches func(MarkGroup) bool, live ActorCheck) []MarkGroup {
	if !enabled || !store || !foreground {
		return nil
	}
	var out []MarkGroup
	for _, group := range state.Groups() {
		if matches(group) && group.live(live) {
			out = append(out, group)
		}
	}
	return out
}
func (group MarkGroup) Matches(page string, pose int, scene, document, repo func() string, modal, ready func() bool) bool {
	return group.Page == page && group.Scene == scene() && group.Document == document() && group.Pose == pose &&
		group.Repository == repo() && !modal() && ready()
}
func MarkAvailability(registered, available bool, ready, modal func() bool) string {
	if !registered {
		return "author_required"
	}
	if !available || !ready() || modal() {
		return "view_not_ready"
	}
	return "available"
}

type MarkLocation struct {
	Page, Scene, Document string
	Pose                  int
}

// MarkAccess is only borrowed by PlanMark. The number reservation follows
// validation of all items. No command is run while checking a request.
type MarkAccess struct {
	Allowed            func(string) bool
	Current            func() (string, bool)
	View, Availability func() string
	Matches            func(MarkGroup) bool
	Location           func() MarkLocation
	Active             func() []MarkGroup
	Resolve            func(repo, ref string) (ViewTarget, bool)
	Reserve            func(int) ([]uint64, error)
}
type MarkPlan struct {
	Command   string
	Admission Admission
	Group     MarkGroup
}

func PlanMark(req automation.Request, r automation.UIRequest, actor collaboration.Actor, grant uint64, state State, access MarkAccess) (MarkPlan, string) {
	existing, exists := state.Mark(r.Group)
	if r.Group != 0 {
		if !exists || !SameActor(existing.Actor, actor) || !access.Allowed(existing.Repository) {
			return MarkPlan{}, "not_found"
		}
		if req.Method == "cli.ui.mark.get" {
			return MarkPlan{Group: existing}, ""
		}
		if existing.Revision != r.Revision {
			return MarkPlan{}, "revision_conflict"
		}
	}
	if req.Method == "cli.ui.mark.clear" {
		return MarkPlan{Command: "ui.mark.clear", Admission: Admission{Actor: actor}, Group: existing}, ""
	}
	repo, ok := access.Current()
	if !ok || !access.Allowed(repo) {
		return MarkPlan{}, "permission_denied"
	}
	if access.View() != r.View {
		return MarkPlan{}, "view_changed"
	}
	if reason := access.Availability(); reason != "available" {
		return MarkPlan{}, reason
	}
	if exists && !access.Matches(existing) {
		return MarkPlan{}, "target_changed"
	}
	loc := access.Location()
	next := MarkGroup{Number: r.Group, Revision: r.Revision + 1, Actor: actor, Repository: repo,
		Page: loc.Page, GrantRevision: grant, Scene: loc.Scene, Document: loc.Document, Pose: loc.Pose}
	group, failure := BuildGroup(next, existing, exists, req.Local, r.Items, access.Active,
		func(ref string) (ViewTarget, bool) { return access.Resolve(repo, ref) }, access.Reserve)
	if failure != "" {
		return MarkPlan{}, failure
	}
	return MarkPlan{Command: "ui.mark.set", Admission: Admission{Actor: actor, Group: &group}, Group: group}, ""
}

type markInput struct {
	cmdexec.Empty
	Target   string `json:"target,omitempty"`
	Revision string `json:"revision,omitempty"`
}

func (p MarkPlan) Arguments() json.RawMessage {
	return cmdexec.EncodeArgs(markInput{Target: strconv.FormatUint(p.Group.Number, 10), Revision: strconv.FormatUint(p.Group.Revision, 10)})
}
func (p MarkPlan) Result(res cmdexec.Result, project func(MarkGroup) automation.Response) automation.Response {
	if res.Error != nil {
		return TodoFailure(TodoError(res.Error.Code, res.Error.Message))
	}
	if p.Command == "ui.mark.clear" {
		return Response(map[string]any{"schemaVersion": 1, "status": "cleared", "group": p.Group.Number}, true)
	}
	return project(p.Group)
}
