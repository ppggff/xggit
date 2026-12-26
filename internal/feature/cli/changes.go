package cli

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
)

type Action uint8

const (
	Configure Action = iota + 1
	Report
	Set
	Clear
	Show
)

type Location struct {
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}
type ConfigureArgs struct {
	Enabled *bool `json:"enabled"`
}
type ReportArgs struct {
	Kind string `json:"kind"`
}
type MarkArgs struct {
	Target   string `json:"target"`
	Revision string `json:"revision"`
}
type clearArgs struct {
	MarkArgs
	Location
}

// Admission exists only on the stack of a verified command submission.
// The wire arguments alone cannot authorize creating or replacing a mark.
type Admission struct {
	Actor collaboration.Actor
	Group *MarkGroup
}
type Inputs struct {
	State                       State
	Saved                       Saved
	Admission                   *Admission
	Session                     uint64
	Connection, Usage, Feedback bool
}

type Change struct {
	action                                Action
	location                              Location
	before, after                         cmdkernel.Target
	kind                                  string
	changed                               bool
	access                                Access
	session                               uint64
	show, clear, visible, usage, feedback bool
	number                                uint64
	group                                 MarkGroup
	exists                                bool
}

func (c Change) Action() Action     { return c.action }
func (c Change) Location() Location { return c.location }
func (c Change) Settings() Saved    { return c.access.Save() }
func (c Change) Effect() (cmdkernel.Target, cmdkernel.Target, string, bool) {
	return c.before, c.after, c.kind, c.changed
}
func (c Change) ClearReport() (bool, bool, bool) { return c.usage, c.feedback, c.clear }
func (c Change) ReportCurrent(s State, open bool, session uint64) bool {
	return open && c.session == session && c.visible == s.ReportVisible(open, session)
}
func (c Change) ValidateMark(live func(MarkGroup) bool, count func() int) error {
	if !live(c.group.detached()) {
		return fmt.Errorf("标记目标已变化")
	}
	if !c.exists && count() >= 32 {
		return fmt.Errorf("当前页的标记已达上限")
	}
	return nil
}

// Apply against the current value: changing a report must not replace the
// marks accumulated since preparation, or vice versa.
func (c Change) Apply(s State, live func(MarkGroup) bool) State {
	switch c.action {
	case Report:
		if c.show {
			return s.WithReport(c.session)
		}
		return s.WithReport(0)
	case Set:
		return s.withGroup(c.group, c.exists, live)
	case Clear:
		return s.withoutGroup(c.number)
	}
	return s
}

func panel(v feature.PanelSummary) cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&v)}}
}
func configure(h Host, args ConfigureArgs) (feature.Intent[Host], error) {
	if args.Enabled == nil {
		return nil, fmt.Errorf("请指定启用状态")
	}
	old := Restore(h.Inputs(Configure).Saved)
	next := old.WithEnabled(*args.Enabled)
	return h.Coordinate(Change{action: Configure, access: next, kind: "automation.configured", changed: true, before: panel(old.Summary()), after: panel(next.Summary())})
}
func report(h Host, args ReportArgs) (feature.Intent[Host], error) {
	input := h.Inputs(Report)
	if !input.Connection || !input.Usage && !input.Feedback {
		return nil, fmt.Errorf("%s", h.Text("CLI 使用记录未开启"))
	}
	visible := input.State.ReportVisible(input.Connection, input.Session)
	show, clear := args.Kind == "show", args.Kind == "clear"
	if !show && args.Kind != "hide" && !clear || clear && !visible {
		return nil, fmt.Errorf("%s", h.Text("请先打开使用报告"))
	}
	target := func(open bool) cmdkernel.Target {
		return panel(feature.PanelSummary{Panel: "cli-report", Visible: open, SettingsSession: input.Session})
	}
	return h.Coordinate(Change{action: Report, session: input.Session, usage: input.Usage, feedback: input.Feedback,
		show: show, clear: clear, visible: visible, kind: "automation.report." + args.Kind, changed: clear || visible != show,
		before: target(visible), after: target(show)})
}

// The historical marks receipt describes the affected group, not its contents.
// It has no Before fact, even for clear and replacement.
func markChange(action Action, args MarkArgs, group MarkGroup, exists bool) Change {
	fact := feature.PanelSummary{Panel: "ai-marks", Selected: args.Target}
	if action == Set {
		fact.Count = len(group.Items)
		fact.Visible = true
	}
	return Change{action: action, group: group.detached(), number: MarkNumber(args.Target), exists: exists, kind: "automation.marks.changed", changed: true, after: panel(fact)}
}
func setMark(h Host, args MarkArgs) (feature.Intent[Host], error) {
	input := h.Inputs(Set)
	number, revision := MarkNumber(args.Target), MarkNumber(args.Revision)
	admitted := input.Admission
	if admitted == nil || admitted.Group == nil || admitted.Group.Number != number || admitted.Group.Revision != revision {
		return nil, fmt.Errorf("标记缺少已核验的 AI 目标")
	}
	_, ok := input.State.marks[number]
	return h.Coordinate(markChange(Set, args, *admitted.Group, ok))
}
func clearMark(h Host, args clearArgs) (feature.Intent[Host], error) {
	input := h.Inputs(Clear)
	group, ok := input.State.Mark(MarkNumber(args.Target))
	if !ok || group.Revision != MarkNumber(args.Revision) {
		return nil, fmt.Errorf("标记已变化，请重新查询")
	}
	if admitted := input.Admission; admitted != nil {
		if !SameActor(group.Actor, admitted.Actor) {
			return nil, fmt.Errorf("标记属于其他作者")
		}
	} else if !h.Matches(group, args.Location) {
		return nil, fmt.Errorf("标记原位置已变化")
	}
	return h.Coordinate(markChange(Clear, args.MarkArgs, MarkGroup{}, true))
}

func show(h Host, args Location) (feature.Intent[Host], error) {
	return h.Coordinate(Change{action: Show, location: args})
}
func (c Change) CheckShow(foreground, admitted bool, original string, view func() string) error {
	if !foreground || !admitted || original != c.location.ProjectionToken || view() != original {
		return &feature.Rejection{Code: "view_changed", Message: "前台现场已变化"}
	}
	return nil
}
