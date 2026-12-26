package app

import (
	"encoding/json"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/undo"
)

// Grouping is an association, never an inverse payload or a definition replay.
// Keep it outside cmdState so original receipt payload hashes remain valid.
type undoGroup = undo.Group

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
	if r.groupIncomplete || s == nil || !a.sessions.Contains(s) {
		return
	}
	s.undo = s.undo.Seal(r.groupEntries, undoGroup{Root: r.view.RequestID, Definition: r.view.DefinitionID, Revision: r.view.Revision, Name: r.view.Name, Count: n})
}

func (a *App) sequenceUndoPlan(redo bool) (*sequencePlan, *userCommandDefinition) {
	s := a.current()
	if s == nil {
		return nil, nil
	}
	replay := s.undo.GroupEntries(redo)
	if len(replay) == 0 {
		return nil, nil
	}
	g := replay[0].group
	cmd := "history.undo"
	if redo {
		cmd = "history.redo"
	}
	d := &userCommandDefinition{ID: g.Definition, Version: 1, Revision: g.Revision, Name: g.Name, Kind: "composite"}
	plan := &sequencePlan{definitions: map[string]*userCommandDefinition{d.ID: d}, redo: redo}
	for _, c := range replay {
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
	if index >= len(r.plan.replay) || r.plan.replay[index].group == nil || !s.undo.Matches(r.plan.redo, r.plan.replay[index]) {
		return fmt.Errorf("组合撤销栈已变化")
	}
	// Repository-only replay never owns the page which it may close/reopen.
	r.page = s.pages.At(0)
	r.pageInstance = r.page.commandInstance
	return nil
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
