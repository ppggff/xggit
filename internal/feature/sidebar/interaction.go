package sidebar

import (
	"errors"
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/sidebarstate"
)

type InteractionSummary struct {
	Cursor       string `json:"cursor"`
	Filtered     bool   `json:"filtered"`
	VisibleRows  int    `json:"visibleRows"`
	ClosedCount  int    `json:"closedCount"`
	ExpansionKey string `json:"expansionKey"`
}

var InteractionFact = cmdkernel.NewFact[InteractionSummary](30, "sidebarInteraction")

func describeInteraction(cursor string, rows []Row, closed map[string]bool, filtered bool) *InteractionSummary {
	value := &InteractionSummary{Cursor: cursor, Filtered: filtered, VisibleRows: len(rows), ExpansionKey: cmdkernel.Key(closed)}
	for _, on := range closed {
		if on {
			value.ClosedCount++
		}
	}
	return value
}

// Interaction owns the final projection. It keeps no page or store. Installing
// it preserves unrelated state, including a filter's other expansion map.
type Interaction struct {
	plan          sidebarstate.Plan
	rows          []Row
	filtered      bool
	before, after InteractionSummary
}

func (args Navigate) Validate(rows []Row, cursor string, window bool) error {
	key := args.Target
	if key == "" {
		if args.Direction == "next" || args.Direction == "previous" {
			return nil
		}
		key = EffectiveCursor(rows, cursor)
	}
	for _, r := range rows {
		if KeyMatches(r, key) {
			if args.Direction == "activate" && !r.Header && !r.Folder && !window {
				return errors.New("此命令需要应用窗口")
			}
			return nil
		}
	}
	return errors.New("侧栏条目已不可见，请重新选择")
}

func (args Expand) CheckScope() error {
	if len(args.TreeChanges) > 0 || args.Expanded == nil || args.Recursive != nil && *args.Recursive || args.Mode != "" && (args.Mode != "all" || args.Target != "") {
		return errors.New("侧栏目录不支持此范围")
	}
	return nil
}

// OpeningAll derives an uncollapsed input so that a bulk command can also
// name directories hidden behind closed groups.
func (s State) OpeningAll(rows []Row, recorded map[string]bool) State {
	open := map[string]bool{}
	for key := range recorded {
		open[key] = false
	}
	for _, r := range rows {
		if r.Header {
			open[r.Target] = false
		}
	}
	return s.WithCollapsed(open).WithFilterCollapsed(nil)
}

func snapshotRows(rows []Row, containersOnly bool) []sidebarstate.Row {
	var out []sidebarstate.Row
	for _, r := range rows {
		container := r.Header || r.Folder
		if !containersOnly || container {
			out = append(out, sidebarstate.Row{Key: RowKey(r), Target: r.Target, Container: container})
		}
	}
	return out
}

// Prepare works from the projected defaults, distinct from the page's saved
// preferences. Only an actual expansion change installs those defaults.
func (s State) Prepare(direction, target string, expanded *bool, rows, containers []Row, project func(State) []Row) (Interaction, error) {
	// sidebarstate.Prepare resolves a stale cursor against the same row keys.
	filtered := s.filter != ""
	closed := s.collapsed
	if filtered {
		closed = s.filterCollapsed
	}
	snapshot := sidebarstate.Snapshot{Cursor: s.cursor, Closed: closed, Rows: snapshotRows(rows, false)}
	request := sidebarstate.Request{Direction: direction, Target: target}
	if expanded != nil {
		request.Direction, request.Expanded = "expand", *expanded
		if target == "" {
			request.Direction, request.All = "", true
			snapshot.Containers = snapshotRows(containers, true)
		}
	}
	plan, err := sidebarstate.Prepare(snapshot, request)
	if err != nil {
		return Interaction{}, err
	}
	v := Interaction{filtered: filtered, plan: plan}
	nextRows := project(v.expansion(s))
	if plan.Cursor != "" {
		plan.Index = slices.IndexFunc(nextRows, func(r Row) bool { return KeyMatches(r, plan.Cursor) })
		if plan.Index < 0 {
			if len(nextRows) > 0 {
				plan.Index = 0
				plan.Cursor = RowKey(nextRows[0])
			} else {
				plan.Cursor = ""
			}
		}
	}
	plan.CursorChanged = plan.Cursor != s.cursor
	v.plan, v.rows = plan, slices.Clone(nextRows)
	v.before = *describeInteraction(s.cursor, rows, closed, filtered)
	v.after = *describeInteraction(plan.Cursor, nextRows, plan.Closed, filtered)
	return v, nil
}

func (v Interaction) expansion(s State) State {
	if !v.plan.ExpansionChanged {
		return s
	}
	if v.filtered {
		return s.WithFilterCollapsed(v.plan.Closed)
	}
	return s.WithCollapsed(v.plan.Closed)
}

func (v Interaction) Install(s State, r Reading) (State, Reading, []Row) {
	r = r.Showing(v.plan.Index)
	if v.plan.CursorChanged && v.plan.Index >= 0 {
		r = r.Revealing(v.plan.Index)
	}
	return v.expansion(s).WithCursor(v.plan.Cursor), r, slices.Clone(v.rows)
}

func (v Interaction) Targets(owner cmdkernel.Owner, reference string) (cmdkernel.Target, cmdkernel.Target) {
	target := func(summary InteractionSummary) cmdkernel.Target {
		return cmdkernel.Target{Owner: owner, Reference: reference, Facts: cmdkernel.Facts{InteractionFact.Of(&summary)}}
	}
	return target(v.before), target(v.after)
}
func (v Interaction) Effects(before, after cmdkernel.Target) []cmdkernel.Effect {
	var facts []cmdkernel.Effect
	if v.plan.CursorChanged {
		facts = append(facts, cmdkernel.Effect{Kind: "sidebar.cursor.applied", Before: before, After: after})
	}
	if v.plan.ExpansionChanged {
		facts = append(facts, cmdkernel.Effect{Kind: "sidebar.expansion.applied", Before: before, After: after})
	}
	return facts
}

// SelectCursor follows a page location. It changes neither the row projection
// nor its expansion, so the receipt contains only the selected reference.
func (s State) SelectCursor(owner cmdkernel.Owner, key string) (State, cmdkernel.Effect) {
	next := s.WithCursor(key)
	target := func(v State) cmdkernel.Target { return cmdkernel.Target{Owner: owner, Reference: v.Cursor()} }
	return next, cmdkernel.Effect{Kind: "sidebar.cursor.applied", Before: target(s), After: target(next)}
}
