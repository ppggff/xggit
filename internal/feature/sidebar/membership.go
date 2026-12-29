package sidebar

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// ReferenceTarget accepts only the current history of the supplied owner.
// Unlike a navigation command, a derived read has no current-page fallback.
func ReferenceTarget[O, P comparable](owner O, current func(O) P, history func(P) bool) P {
	var absent P
	var none O
	if owner == none {
		return absent
	}
	p := current(owner)
	if p == absent || !history(p) {
		return absent
	}
	return p
}

func ReferenceKey(run, identity, location string, q gitread.Query, refs []gitread.Ref, executor gitread.Executor, err error) string {
	errorKey := ""
	if err != nil {
		errorKey = err.Error()
	}
	return cmdkernel.Key([]any{run, identity, location, FullScope(q), refs, executor, errorKey})
}
func (m Membership) Leave(foreground, busy bool) bool { return !foreground && (busy || m.Key() != "") }
func (s State) WantsReferences(closing, foreground, history bool) bool {
	return !closing && foreground && s.Scope() == References && history
}

type ReferencePlan struct{ Reset, Start bool }

// Invalidate an earlier result before waiting for a replacement history.
// Otherwise the next frame could display a different query's membership.
func (m Membership) Plan(key string, restoring, loading, window bool) ReferencePlan {
	reset := restoring || m.Key() != "" && m.Key() != key
	if reset {
		m = Membership{}
	}
	return ReferencePlan{Reset: reset, Start: !loading && !restoring && key != m.Key() && window}
}
