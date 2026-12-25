package app

import (
	"encoding/json"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/favorites"
	"xggit/internal/operation"
)

// Provenance, never inverse instructions or authorization to replay an Effect.
// Each reference binds an observed receipt to the separately stored payload.
type UndoReceiptReference struct {
	Version     int                  `json:"version"`
	OperationID string               `json:"operationId,omitempty"`
	ExecutionID string               `json:"executionId"`
	CommandID   string               `json:"commandId"`
	Sequence    uint64               `json:"sequence"`
	Effect      string               `json:"effect"`
	Token       cmdkernel.StateToken `json:"committedToken"`
	PayloadKey  string               `json:"payloadKey"`
}

func cloneUndoReference(v *UndoReceiptReference) *UndoReceiptReference {
	if v == nil {
		return nil
	}
	copy := *v
	return &copy
}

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

func undoPayloadKey(c undoCommand) string { return cmdkernel.Key(cmdState(c)) }
func undoReference(e *cmdexec.Execution, r cmdkernel.Receipt, effect string, c undoCommand) *UndoReceiptReference {
	return &UndoReceiptReference{Version: 1, OperationID: e.Result.ActionID, ExecutionID: r.ExecutionID, CommandID: e.Result.CommandID, Sequence: r.Sequence, Effect: effect, Token: r.CommittedToken, PayloadKey: undoPayloadKey(c)}
}
func undoIdentity(s string, max int) bool {
	if s == "" || len(s) > max {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune(".-_:", c)) {
			return false
		}
	}
	return true
}
func validUndoReference(v *UndoReceiptReference, c undoCommand) bool {
	if v == nil {
		return true
	}
	return v.Version == 1 && undoIdentity(v.ExecutionID, 80) && undoIdentity(v.CommandID, 128) && undoIdentity(v.Effect, 128) && undoIdentity(v.Token.Run, 80) && v.Sequence > 0 && (v.OperationID == "" || undoIdentity(v.OperationID, 80)) && v.PayloadKey == undoPayloadKey(c)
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
	undoProjectionOf(e).pending = append(undoProjectionOf(e).pending, stagedUndo{owner: s, command: c, sequence: uint64(len(e.Kernel.Result.Receipts) + 1)})
	return true
}
func undoOriginEffect(kind string, f cmdkernel.Effect) bool {
	switch kind {
	case "favorite":
		return f.Kind == "favorite.applied" && favorites.FavoriteFact.In(f.Before) != nil && favorites.FavoriteFact.In(f.After) != nil
	case "filter", "scope":
		return f.Kind == "page.body.ready" && bodyFact.In(f.After) != nil && bodyFact.In(f.After).Kind == "history"
	case "close-page":
		return f.Kind == "page.closed"
	}
	return false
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
		if (f.Kind != "undo.applied" && f.Kind != "redo.applied") || undoFact.In(f.After) == nil {
			continue
		}
		v := undoFact.In(f.After)
		s := n.moveOwner
		if s == nil || n.moveSequence != r.Sequence || !a.sessions.Contains(s) || s.repo.Identity() != v.Repository {
			continue
		}
		stack := s.undo.past
		if v.Position == "future" {
			stack = s.undo.future
		}
		if len(stack) == 0 {
			continue
		}
		i := len(stack) - 1
		if stack[i].id == v.EntryID && stack[i].kind == v.Kind && undoPayloadKey(stack[i]) == v.PayloadKey {
			stack[i].latest = undoReference(e, r, f.Kind, stack[i])
		}
	}
}

// A bounded query of the top entries; the inverse payload remains private.
type UIUndoEntry struct {
	GroupRemaining int                   `json:"groupRemaining,omitempty"`
	Group          *undoGroup            `json:"group,omitempty"`
	ID             string                `json:"id,omitempty"`
	Kind           string                `json:"kind"`
	PayloadKey     string                `json:"payloadKey"`
	Linked         bool                  `json:"linked"`
	Origin         *UndoReceiptReference `json:"origin,omitempty"`
	Latest         *UndoReceiptReference `json:"latest,omitempty"`
}

func undoEntryState(c undoCommand) *UIUndoEntry {
	return &UIUndoEntry{Group: cloneUndoGroup(c.group), ID: c.id, Kind: c.kind, PayloadKey: undoPayloadKey(c), Linked: c.origin != nil, Origin: cloneUndoReference(c.origin), Latest: cloneUndoReference(c.latest)}
}

// Only these four existing inverse payload kinds are executable. Corrupt or
// unsupported observational links are discarded without fabricating old data.
func normalizeUndoLinks(c *undoCommand) {
	if !validUndoGroup(c.group) {
		c.group = nil
	}
	if c.id != "" && !undoIdentity(c.id, 80) {
		c.id = ""
		c.origin = nil
		c.latest = nil
	}
	if c.id == "" || !validUndoReference(c.origin, *c) || c.origin != nil && c.origin.Effect != undoOriginKind(c.kind) {
		c.origin = nil
	}
	if c.origin == nil {
		c.group = nil
	}
	if c.id == "" || !validUndoReference(c.latest, *c) || c.latest != nil && !((c.latest.CommandID == "history.undo" && c.latest.Effect == "undo.applied") || (c.latest.CommandID == "history.redo" && c.latest.Effect == "redo.applied")) {
		c.latest = nil
	}
}
func sameUndoPayload(a, b undoCommand) bool {
	return a.id == b.id && undoPayloadKey(a) == undoPayloadKey(b)
}

const undoPayloadLimit = 256 << 10
const undoProvenanceLimit = 4 << 10

func undoOriginKind(kind string) string {
	switch kind {
	case "favorite":
		return "favorite.applied"
	case "filter", "scope":
		return "page.body.ready"
	case "close-page":
		return "page.closed"
	}
	return ""
}
func validUndoSize(c undoCommand) bool {
	payload, err := json.Marshal(cmdState(c))
	if err != nil || len(payload) > undoPayloadLimit {
		return false
	}
	metadata, err := json.Marshal(struct {
		ID             string
		Origin, Latest *UndoReceiptReference
		Group          *undoGroup
	}{c.id, c.origin, c.latest, c.group})
	return err == nil && len(metadata) <= undoProvenanceLimit
}

// Derived from this direction's actual stack, not the original cohort size.
func undoStackEntryState(stack []undoCommand) *UIUndoEntry {
	if len(stack) == 0 {
		return nil
	}
	top := stack[len(stack)-1]
	out := undoEntryState(top)
	if top.group != nil {
		for i := len(stack) - 1; i >= 0; i-- {
			if stack[i].group == nil || *stack[i].group != *top.group {
				break
			}
			out.GroupRemaining++
		}
	}
	return out
}
