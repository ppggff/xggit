package history

import (
	"fmt"
	"iter"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/historyread"
	"xggit/internal/rowset"
)

type SelectRequest struct {
	Mode            string                   `json:"mode,omitempty"`
	Repository      string                   `json:"repository,omitempty"`
	Page            string                   `json:"page,omitempty"`
	ProjectionToken string                   `json:"projectionToken,omitempty"`
	SelectionToken  string                   `json:"selectionToken,omitempty"`
	Commits         []string                 `json:"commits,omitempty"`
	Target          string                   `json:"target,omitempty"`
	First           string                   `json:"first,omitempty"`
	Last            string                   `json:"last,omitempty"`
	Operation       string                   `json:"operation,omitempty"`
	Ranges          []cmdexec.SelectionRange `json:"ranges,omitempty"`
	Cursor          string                   `json:"cursor,omitempty"`
}

type Projection struct {
	State    State
	Owner    cmdkernel.Owner
	Index    *graph.CommitIndex
	Instance uint64
	Token    string
}

func (s State) SelectionToken(instance uint64) string {
	return fmt.Sprintf("selection:%d:%d", instance, s.selected.Revision())
}
func (s State) HasSelection() bool {
	if s.selected.Len() == 0 {
		return false
	}
	for i := range s.commits {
		if s.selected.Has(s.commits[i].OID) {
			return true
		}
	}
	return false
}
func (p Projection) SelectedCommits() []gitread.Commit {
	if small, ok := p.small(p.State.selected); ok {
		return small
	}
	var out []gitread.Commit
	for i := range p.State.commits {
		if p.State.selected.Has(p.State.ID(i)) {
			out = append(out, p.State.Commit(i))
		}
	}
	return out
}
func (p Projection) SelectedIDs() []string {
	if small, ok := p.small(p.State.selected); ok {
		var out []string
		for _, c := range small {
			out = append(out, c.OID)
		}
		return out
	}
	var out []string
	for i := range p.State.commits {
		if p.State.selected.Has(p.State.ID(i)) {
			out = append(out, p.State.ID(i))
		}
	}
	return out
}
func (p Projection) Target() cmdkernel.Target {
	target := cmdkernel.Target{Owner: p.Owner, SelectionCount: p.State.selected.Len(), SelectionKey: p.State.SelectionToken(p.Instance)}
	if target.SelectionCount <= 2 {
		target.ObjectIDs = p.SelectedIDs()
	}
	return target
}

// Choice holds a complete next selection. Applying it keeps the latest
// reading and layout values. A small reselect preserves the revision.
type Choice struct {
	next           State
	ids            []string
	chosen         []gitread.Commit
	row            int
	hiddenCursor   string
	before, target cmdkernel.Target
}

func (c *Choice) Row() int                  { return c.row }
func (c *Choice) Unchanged() bool           { return c.before.SelectionKey == c.target.SelectionKey }
func (c *Choice) Commits() []gitread.Commit { return detachedCommits(c.chosen) }
func (c *Choice) Targets() (cmdkernel.Target, cmdkernel.Target) {
	return c.before.Clone(), c.target.Clone()
}
func (s State) WithChoice(c *Choice) State {
	s.selected, s.row, s.hiddenGraphCursor = c.next.selected, c.next.row, c.next.hiddenGraphCursor
	return s
}
func (c *Choice) Effect(previous State) cmdkernel.Effect {
	before, after := c.Targets()
	before.CursorOID, after.CursorOID = previous.Cursor(), c.next.Cursor()
	return cmdkernel.Effect{Kind: "history.selection.applied", Before: before, After: after}
}
func SelectionField(mode, key string) bool {
	switch key {
	case "mode", "repository", "page", "cursor":
		return true
	case "projectionToken":
		return mode != "clear" && mode != "replace"
	case "selectionToken":
		return mode == "toggle" || mode == "range" || mode == "ranges"
	case "commits":
		return mode == "replace"
	case "target":
		return mode == "toggle"
	case "first", "last", "operation":
		return mode == "range"
	case "ranges":
		return mode == "ranges"
	}
	return false
}

// One or two visible commits are the common navigation case. Folded keys use
// the loaded traversal so a hidden selection keeps its original ordering.
func (p Projection) small(selected interface {
	Len() int
	All() iter.Seq[string]
}) ([]gitread.Commit, bool) {
	if selected.Len() == 0 {
		return nil, true
	}
	if selected.Len() > 2 || p.State.Visible() == 0 || p.State.Len() != p.State.Visible() {
		return nil, false
	}
	if p.Index == nil {
		return nil, false
	}
	var indices [2]int
	n := 0
	for id := range selected.All() {
		i, ok := p.Index.Lookup(id)
		if !ok || i >= p.State.Len() || p.State.ID(i) != id {
			return nil, false
		}
		indices[n] = i
		n++
	}
	if n == 2 && indices[0] > indices[1] {
		indices[0], indices[1] = indices[1], indices[0]
	}
	commits := make([]gitread.Commit, n)
	for j, i := range indices[:n] {
		commits[j] = p.State.Commit(i)
	}
	return commits, true
}

func (p Projection) Choose(args SelectRequest, present map[string]bool) (*Choice, error) {
	if args.ProjectionToken != "" && args.ProjectionToken != p.Token {
		return nil, fmt.Errorf("历史行已变化，请重新查询")
	}
	if args.SelectionToken != "" && args.SelectionToken != p.State.SelectionToken(p.Instance) {
		return nil, fmt.Errorf("选集已变化，请重新查询")
	}
	allowed := map[string]map[string]bool{
		"replace": {"commits": true}, "all": {}, "clear": {}, "toggle": {"target": true},
		"range": {"first": true, "last": true, "operation": true}, "ranges": {"ranges": true},
	}
	fields, ok := allowed[args.Mode]
	if !ok {
		return nil, fmt.Errorf("请选择选择方式")
	}
	for key := range present {
		if !fields[key] && key != "mode" && key != "page" && key != "repository" && key != "projectionToken" && key != "selectionToken" && key != "cursor" {
			return nil, fmt.Errorf("选择方式不接受参数：%s", key)
		}
	}
	if args.Mode != "clear" && args.Mode != "replace" && args.ProjectionToken == "" {
		return nil, fmt.Errorf("批量选择需要历史行版本")
	}
	if (args.Mode == "toggle" || args.Mode == "ranges" || args.Mode == "range" && args.Operation != "replace") && args.SelectionToken == "" {
		return nil, fmt.Errorf("增减选择需要选集版本")
	}
	check := func(id string) (int, error) {
		row, ok := p.Index.Lookup(id)
		if !ok || row >= p.State.Visible() || p.State.VisibleID(row) != id || !historyread.FixedRevision(id) {
			return 0, fmt.Errorf("提交不在当前可选择历史中：%s", id)
		}
		return row, nil
	}
	var selected rowset.Set[string]
	if args.Mode == "toggle" || args.Mode == "ranges" || args.Mode == "range" && args.Operation != "replace" {
		for id := range p.State.Selected().All() {
			selected.Add(id)
		}
	}
	switch args.Mode {
	case "replace":
		if args.Commits == nil {
			return nil, fmt.Errorf("请提供提交数组，清空可使用空数组")
		}
		for _, id := range args.Commits {
			if _, err := check(id); err != nil {
				return nil, err
			}
			selected.Add(id)
		}
	case "all":
		for _, visibleID := range p.State.VisibleIDs() {
			selected.Add(visibleID)
		}
	case "toggle":
		if _, err := check(args.Target); err != nil {
			return nil, err
		}
		if selected.Has(args.Target) {
			selected.Remove(args.Target)
		} else {
			selected.Add(args.Target)
		}
	case "range", "ranges":
		ranges := args.Ranges
		if args.Mode == "range" {
			ranges = []cmdexec.SelectionRange{{First: args.First, Last: args.Last, Operation: args.Operation}}
		}
		// An empty list of ranges is a cursor-only change.
		for _, r := range ranges {
			lo, err := check(r.First)
			if err != nil {
				return nil, err
			}
			hi, err := check(r.Last)
			if err != nil {
				return nil, err
			}
			if lo > hi {
				lo, hi = hi, lo
			}
			if r.Operation != "replace" && r.Operation != "add" && r.Operation != "remove" {
				return nil, fmt.Errorf("区间操作无效")
			}
			if r.Operation == "replace" {
				selected.Clear()
			}
			for i := lo; i <= hi; i++ {
				id := p.State.VisibleID(i)
				if r.Operation == "remove" {
					selected.Remove(id)
				} else {
					selected.Add(id)
				}
			}
		}
	}
	intent := &Choice{row: p.State.Row(), before: p.Target()}
	if small, ok := p.small(&selected); ok {
		for _, commit := range small {
			intent.ids = append(intent.ids, commit.OID)
			intent.chosen = append(intent.chosen, commit)
		}
	} else {
		for i := range p.State.commits {
			id := p.State.commits[i].OID
			if selected.Has(id) {
				intent.ids = append(intent.ids, id)
				if len(intent.chosen) < 2 {
					intent.chosen = append(intent.chosen, p.State.Commit(i))
				}
			}
		}
	}
	if len(intent.ids) > 2 {
		intent.chosen = nil
	}
	if args.Cursor != "" {
		var err error
		intent.row, err = check(args.Cursor)
		if err != nil {
			return nil, err
		}
	} else if len(intent.ids) > 0 {
		cursor := intent.ids[0]
		if selected.Has(p.State.Cursor()) && (args.Mode == "toggle" || args.Mode == "range" && args.Operation != "replace" || args.Mode == "ranges") {
			cursor = p.State.Cursor()
		}
		if row, visible := p.Index.Lookup(cursor); visible {
			intent.row = row
		} else {
			intent.row, intent.hiddenCursor = -1, cursor
		}
	} else {
		intent.row = -1
	}
	intent.next = p.State.Selecting(intent.ids).WithRow(intent.row).WithHiddenCursor(intent.hiddenCursor)
	intent.target = cmdkernel.Target{Owner: intent.before.Owner, SelectionCount: intent.next.Selected().Len()}
	if len(intent.ids) <= 2 {
		intent.target.ObjectIDs = slices.Clone(intent.ids)
	}
	intent.target.SelectionKey = intent.next.SelectionToken(p.Instance)
	return intent, nil
}

// Resolve shares the declared and internal selection admission path. The
// host binds the actual page and any explicit request fields exactly once.
func (v SelectRequest) Resolve(lookup func(SelectRequest) (Projection, map[string]bool, error)) (*Choice, error) {
	p, present, err := lookup(v)
	if err != nil {
		return nil, err
	}
	return p.Choose(v, present)
}

func (c *Choice) NeedsHandoff(ready, reuse bool) bool { return !c.Unchanged() || !ready && !reuse }

// HasSelectedCommit checks the same set as SelectedCommits without
// cloning commit bodies for a menu enablement check. A stale or incomplete
// index cannot decide absence.
func (p Projection) HasSelectedCommit() bool {
	if p.Index != nil {
		for id := range p.State.selected.All() {
			if i, ok := p.Index.Lookup(id); ok && i < p.State.Len() && p.State.ID(i) == id {
				return true
			}
			break
		}
	}
	return p.State.HasSelection()
}
