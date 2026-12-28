package app

// Cross-feature coordination. Associate staged inverses with their originating command
// receipts and committed effects.

import (
	"xggit/internal/feature/undo"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

// Provenance, never inverse instructions or authorization to replay an Effect.
// Each reference binds an observed receipt to the separately stored payload.
type UndoReceiptReference = undo.Reference

type stagedUndo struct {
	owner   *session
	command undoCommand
}
type undoProjection struct {
	moveOwner *session
	queue     undo.Queue
	pending   []stagedUndo
}

func undoProjectionOf(e *cmdexec.Execution) *undoProjection {
	return cmdexec.ValueOf[undoProjection](e)
}

func (a *App) prepareUndoProjection(e *cmdexec.Execution) {
	e.Attach(&undoProjection{})
	terminal := e.Kernel.OnTerminal
	e.Kernel.OnTerminal = func() {
		cmdexec.Detach[undoProjection](e)
		cmdexec.Detach[sequenceParent](e)
		if terminal != nil {
			terminal()
		}
	}
}

// Called inside a prepared swap. Admission or a failed/canceled read cannot
// enqueue inverse data; installation waits until that exact receipt commits.
func stageUndo(e *cmdexec.Execution, s *session, c undoCommand) bool {
	if e == nil || e.Kernel == nil || !e.Kernel.Applying || undoProjectionOf(e) == nil || s == nil {
		if e != nil && e.Kernel != nil {
			e.Fail("missing_undo_contract", "缺少原撤销发布合同")
		}
		return false
	}
	projection := undoProjectionOf(e)
	projection.queue = projection.queue.Staged(uint64(len(e.Kernel.Result.Receipts) + 1))
	projection.pending = append(projection.pending, stagedUndo{owner: s, command: c})
	return true
}

func (a *App) consumeUndoReceipt(e *cmdexec.Execution, r cmdkernel.Receipt) {
	n := undoProjectionOf(e)
	if n == nil {
		return
	}
	next, delivery, accepted := n.queue.Advance(e.Result.RequestID, r)
	if !accepted {
		return
	}
	pending, due := undo.Release(delivery, n.pending)
	n.queue, n.pending = next, pending
	publication := undo.Publication{Action: e.Result.ActionID, Command: e.Result.CommandID, Receipt: r}
	for _, v := range due {
		if !a.sessions.Contains(v.owner) {
			continue
		}
		rule, ok := inverseRegistry.Lookup(v.command.Kind)
		if !ok {
			continue
		}
		c, matched := undo.Origin(publication, v.command, rule)
		if !matched {
			continue
		}
		if v.owner.pushUndo(c) {
			a.collectSequenceUndo(e, v.owner, c.ID)
		} else {
			a.collectSequenceUndo(e, v.owner, "")
		}
	}
	s := n.moveOwner
	if s == nil || !a.sessions.Contains(s) {
		return
	}
	for _, f := range r.Effects {
		if link, ok := n.queue.Link(publication, f, s.repo.Identity); ok {
			s.undo = s.undo.Linked(link.Future, link.Entry, link.Kind, link.Reference)
		}
	}

}
