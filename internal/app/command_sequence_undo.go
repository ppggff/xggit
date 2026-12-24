package app

import (
	"encoding/json"
	"fmt"
	"xggit/internal/cmdexec"
)

// Grouping is an association, never an inverse payload or a definition replay.
// Keep it outside cmdState so original receipt payload hashes remain valid.
type undoGroup struct {
	Root       string `json:"root"`
	Definition string `json:"definition"`
	Revision   uint64 `json:"revision"`
	Name       string `json:"name"`
	Count      int    `json:"count"`
}

func cloneUndoGroup(g *undoGroup) *undoGroup {
	if g == nil {
		return nil
	}
	v := *g
	return &v
}
func validUndoGroup(g *undoGroup) bool {
	return g == nil || undoIdentity(g.Root, 80) && userDefinitionID(g.Definition) && g.Revision > 0 && len(g.Name) <= 128 && g.Count > 0 && g.Count <= undoCapacity
}
func reversibleSequencePlan(plan *sequencePlan) error {
	if plan.leaves > undoCapacity {
		return fmt.Errorf("可逆组合最多 50 个步骤")
	}
	for _, d := range plan.definitions {
		for _, step := range d.Steps {
			if plan.definitions[step.Command] != nil {
				continue
			}
			def, _ := findCommand(step.Command)
			if commandDefinitionInfo(def).Kind == "query" {
				continue
			}
			switch step.Command {
			case "favorite.set", "history.search", "history.scope", "history.filters.clear", "history.filter.add", "history.condition.remove", "page.close":
			default:
				return fmt.Errorf("此步骤不支持组合撤销：%s", step.Command)
			}
		}
	}
	return nil
}
func (a *App) collectSequenceUndo(e *cmdexec.Execution, s *session, id string) {
	r := sequenceOwnerOf(e)
	if r == nil || r.groupOwner != s {
		return
	}
	if id == "" {
		r.groupIncomplete = true
		return
	}
	r.groupEntries = append(r.groupEntries, id)
}
func (a *App) sealSequenceUndo(r *commandSequenceRun) {
	s := r.groupOwner
	n := len(r.groupEntries)
	if r.groupIncomplete || s == nil || !a.sessions.Contains(s) || n == 0 || n > undoCapacity || len(s.undo.past) < n {
		return
	}
	top := s.undo.past[len(s.undo.past)-n:]
	for i, c := range top {
		if c.id != r.groupEntries[i] || c.origin == nil {
			return
		}
	}
	g := &undoGroup{r.view.RequestID, r.view.DefinitionID, r.view.Revision, r.view.Name, n}
	for i := range top {
		top[i].group = cloneUndoGroup(g)
	}
}
func (a *App) sequenceUndoPlan(redo bool) (*sequencePlan, *userCommandDefinition) {
	s := a.current()
	if s == nil {
		return nil, nil
	}
	stack := s.undo.past
	if redo {
		stack = s.undo.future
	}
	if len(stack) == 0 || stack[len(stack)-1].group == nil {
		return nil, nil
	}
	g := stack[len(stack)-1].group
	cmd := "history.undo"
	if redo {
		cmd = "history.redo"
	}
	d := &userCommandDefinition{ID: g.Definition, Version: 1, Revision: g.Revision, Name: g.Name, Kind: "composite"}
	plan := &sequencePlan{definitions: map[string]*userCommandDefinition{d.ID: d}, redo: redo}
	for i := len(stack) - 1; i >= 0 && len(plan.replay) < undoCapacity; i-- {
		c := stack[i]
		if c.group == nil || *c.group != *g {
			break
		}
		step := definitionStep{ID: fmt.Sprintf("inverse-%d", len(d.Steps)+1), Command: cmd, Version: 1, Arguments: json.RawMessage(`{}`)}
		d.Steps = append(d.Steps, step)
		plan.replay = append(plan.replay, c)
	}
	plan.leaves = len(d.Steps)
	return plan, d
}
func (a *App) checkSequenceInverse(r *commandSequenceRun, index int) error {
	if r.plan.replay == nil {
		return nil
	}
	s := r.owner
	if s == nil || s != a.current() || s.pages.Len() == 0 {
		return fmt.Errorf("组合撤销目标已变化")
	}
	stack := s.undo.past
	if r.plan.redo {
		stack = s.undo.future
	}
	if index >= len(r.plan.replay) || len(stack) == 0 || !sameUndoPayload(stack[len(stack)-1], r.plan.replay[index]) || stack[len(stack)-1].group == nil || *stack[len(stack)-1].group != *r.plan.replay[index].group {
		return fmt.Errorf("组合撤销栈已变化")
	}
	// Repository-only replay never owns the page which it may close/reopen.
	r.page = s.pages.At(0)
	r.pageInstance = r.page.commandInstance
	return nil
}

// Evicting an inverse or invalidating Redo cannot leave a misleading complete
// group on the retained entries. Single payloads remain usable independently.
func (s *session) clearDiscardedUndoGroups(discarded []undoCommand) {
	roots := map[string]bool{}
	for _, c := range discarded {
		if c.group != nil {
			roots[c.group.Root] = true
		}
	}
	for _, stack := range [][]undoCommand{s.undo.past, s.undo.future} {
		for i := range stack {
			if stack[i].group != nil && roots[stack[i].group.Root] {
				stack[i].group = nil
			}
		}
	}
}
func (s *session) normalizeUndoGroups() {
	counts := map[string]int{}
	groups := map[string]undoGroup{}
	bad := map[string]bool{}
	for _, stack := range [][]undoCommand{s.undo.past, s.undo.future} {
		for _, c := range stack {
			if c.group == nil {
				continue
			}
			g := *c.group
			if old, ok := groups[g.Root]; ok && old != g {
				bad[g.Root] = true
			}
			groups[g.Root] = g
			counts[g.Root]++
		}
	}
	for _, stack := range [][]undoCommand{s.undo.past, s.undo.future} {
		for i := range stack {
			g := stack[i].group
			if g != nil && (bad[g.Root] || counts[g.Root] != g.Count) {
				stack[i].group = nil
			}
		}
	}
}

func sequenceStepHasEffects(r *commandSequenceRun, result cmdexec.Result) bool {
	if r.plan.replay != nil {
		for _, receipt := range result.Receipts {
			for _, effect := range receipt.Effects {
				if effect.Kind == "undo.applied" || effect.Kind == "redo.applied" {
					return true
				}
			}
		}
		return false
	}
	return len(result.Receipts) > 0 || result.CommittedToken != nil
}
