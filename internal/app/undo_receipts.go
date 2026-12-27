package app

// Cross-feature coordination. Associate staged inverses with their originating command
// receipts and committed effects.

import (
	"xggit/internal/feature/undo"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/operation"
)

// Provenance, never inverse instructions or authorization to replay an Effect.
// Each reference binds an observed receipt to the separately stored payload.
type UndoReceiptReference = undo.Reference

type stagedUndo struct {
	owner    *session
	command  undoCommand
	sequence uint64
}
type undoProjection struct {
	moveOwner    *session
	moveSequence uint64
	through      uint64
	pending      []stagedUndo
}

func undoProjectionOf(e *cmdexec.Execution) *undoProjection {
	return cmdexec.ValueOf[undoProjection](e)
}

func undoPayloadKey(c undoCommand) string { return undo.Key(c) }
func undoReference(e *cmdexec.Execution, r cmdkernel.Receipt, effect string, c undoCommand) *UndoReceiptReference {
	return &UndoReceiptReference{Version: 1, OperationID: e.Result.ActionID, ExecutionID: r.ExecutionID, CommandID: e.Result.CommandID, Sequence: r.Sequence, Effect: effect, Token: r.CommittedToken, PayloadKey: undoPayloadKey(c)}
}
func undoIdentity(s string, max int) bool { return undo.Identity(s, max) }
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
	undoProjectionOf(e).pending = append(undoProjectionOf(e).pending, stagedUndo{owner: s, command: c, sequence: uint64(len(e.Kernel.Result.Receipts) + 1)})
	return true
}
func undoOriginEffect(kind string, f cmdkernel.Effect) bool {
	rule, ok := inverseRegistry.Lookup(kind)
	return ok && rule.Matches(f)
}

func undoOriginKind(kind string) string {
	if rule, ok := inverseRegistry.Lookup(kind); ok {
		return rule.Origin()
	}
	return ""
}

func (a *App) consumeUndoReceipt(e *cmdexec.Execution, r cmdkernel.Receipt) {
	n := undoProjectionOf(e)
	if n == nil || r.ExecutionID != e.Result.RequestID || r.Sequence == 0 || r.Sequence <= n.through {
		return
	}
	n.through = r.Sequence
	pending := n.pending
	n.pending = nil
	for _, v := range pending {
		if v.sequence > r.Sequence {
			n.pending = append(n.pending, v)
			continue
		}
		if v.sequence != r.Sequence || !a.sessions.Contains(v.owner) {
			continue
		}
		for _, effect := range r.Effects {
			if undoOriginEffect(v.command.kind, effect) {
				if v.command.id == "" {
					v.command.id = operation.Token()
				}
				v.command.origin = undoReference(e, r, effect.Kind, v.command)
				if v.owner.pushUndo(v.command) {
					a.collectSequenceUndo(e, v.owner, v.command.id)
				} else {
					a.collectSequenceUndo(e, v.owner, "")
				}
				break
			}
		}
	}
	for _, f := range r.Effects {
		if (f.Kind != "undo.applied" && f.Kind != "redo.applied") || undo.UndoFact.In(f.After) == nil {
			continue
		}
		v := undo.UndoFact.In(f.After)
		s := n.moveOwner
		if s == nil || n.moveSequence != r.Sequence || !a.sessions.Contains(s) || s.repo.Identity() != v.Repository {
			continue
		}
		ref := UndoReceiptReference{Version: 1, OperationID: e.Result.ActionID, ExecutionID: r.ExecutionID, CommandID: e.Result.CommandID, Sequence: r.Sequence, Effect: f.Kind, Token: r.CommittedToken, PayloadKey: v.PayloadKey}
		s.undo = s.undo.Linked(v.Position == "future", v.EntryID, v.Kind, ref)
	}
}
