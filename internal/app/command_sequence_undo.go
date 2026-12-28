package app

// Cross-feature coordination. Bind inverse commands to the original undo stack and owner.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/sequence"
	"xggit/internal/feature/undo"
)

// Grouping is an association, never an inverse payload or a definition replay.
// Keep it outside the inverse payload so original receipt payload hashes remain valid.
type undoGroup = undo.Group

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
func (a *App) sealSequenceUndo(r *commandSequenceRun, info sequence.Completion) {
	s := r.groupOwner
	n := len(r.groupEntries)
	if r.groupIncomplete || s == nil || !a.sessions.Contains(s) {
		return
	}
	s.sealUndoGroup(r.groupEntries, undoGroup{Root: info.RequestID, Definition: info.DefinitionID, Revision: info.Revision, Name: info.Name, Count: n})
}

func (a *App) sequenceUndoPlan(redo bool) *sequencePlan {
	s := a.current()
	if s == nil {
		return nil
	}
	replay := s.undo.GroupEntries(redo)
	if len(replay) == 0 {
		return nil
	}
	g := replay[0].Group
	return &sequencePlan{prepared: sequence.InverseSteps(g.Definition, g.Name, g.Revision, len(replay), redo), replay: replay, redo: redo}
}

func (a *App) checkSequenceInverse(r *commandSequenceRun, index int) error {
	if r.inverse == nil {
		return nil
	}
	s := r.owner
	err := sequence.CheckInverse(s != nil && s == a.current() && s.pages.Len() != 0, index, len(r.inverse), func() bool {
		return r.inverse[index].Group != nil && s.undo.Matches(r.redo, r.inverse[index])
	})
	if err != nil {
		return err
	}
	// Repository-only replay may close or reopen its previous page.
	r.page = s.pages.At(0)
	return nil
}
