package undo

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Resolve validates the execution envelope before inspecting an entry.
// Looking up the potentially expensive projection is unnecessary when the
// caller did not supply a token.
func (r Request) Resolve(closing, present bool, token func() string) error {
	switch {
	case closing:
		return fmt.Errorf("缺少正式逆向命令合同")
	case !present:
		return fmt.Errorf("原逆向仓库已变化")
	case r.ProjectionToken != "" && r.ProjectionToken != token():
		return fmt.Errorf("逆向栈已变化，请重新查询")
	}
	return nil
}

func (r Request) RequireStore(blocked bool) error {
	if blocked {
		return fmt.Errorf("会话状态存储不可用，原逆向栈已保留")
	}
	return nil
}

// Registry and payload validation must succeed before the host can ask
// a particular inverse whether its live endpoint is still reachable.
func Ready[T interface {
	Record[T]
	Valid(feature.Inverse, bool) bool
}, A feature.Inverse](stack State[T], redo, busy bool, lookup func(string) (A, bool)) (T, A, string) {
	var zero A
	c, reason := stack.Next(redo, busy)
	if reason != "" {
		return c, zero, reason
	}
	action, ok := lookup(c.Metadata().Kind)
	if !ok || !c.Valid(action, true) {
		return c, zero, "逆向载荷无效或不支持"
	}
	return c, action, ""
}
func GuardFor(g cmdkernel.Guard, repositoryOnly bool) cmdkernel.Guard {
	if repositoryOnly {
		g.Owner.PageID, g.PageIncarnation = "", 0
	}
	return g
}
func (s State[T]) ReplayCurrent(redo, applied bool, entry T, before cmdkernel.Target, current func() cmdkernel.Target) bool {
	if !s.Matches(redo != applied, entry) {
		return false
	}
	return applied || UndoFact.In(current()).StateKey == UndoFact.In(before).StateKey
}
func (s State[T]) PrepareMove(redo bool, c T, before, after cmdkernel.Target) (State[T], cmdkernel.Effect) {
	next := s.Move(redo, c)
	return next, s.Effect(next, redo, c, before, after)
}

// OutputID is shared by the paired persistence preview and the eventual
// stack move. Neither creates a second identity for the same inverse.
func OutputID(original, reserved string, allocate func() string) (id, reservation string) {
	if original != "" {
		return original, reserved
	}
	if reserved == "" {
		reserved = allocate()
	}
	return reserved, reserved
}

// A re-created page cannot already be occupied while preparation still
// owns focus. Once applied, verify the actual installed instance.
type ReplayScope struct{ WatchFocus, Creating, Applied, RepositoryOnly bool }

func (v ReplayScope) Recheck(focused, occupied func() bool, live func() cmdkernel.Guard, samePage func() bool) (cmdkernel.Guard, bool) {
	if v.WatchFocus && !v.Applied && (!focused() || v.Creating && occupied()) {
		return cmdkernel.Guard{}, false
	}
	g := GuardFor(live(), v.RepositoryOnly)
	if !v.RepositoryOnly && !(v.Creating && !v.Applied) && !samePage() {
		return cmdkernel.Guard{}, false
	}
	return g, true
}
