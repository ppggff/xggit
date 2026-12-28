package app

// Cross-feature coordination. Resolve an undo request to the current repository, stack
// version and replay execution.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/undo"
	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/sessionstate"
)

// An inverse owns the exact stored payload and stack endpoint, not a log line
// or a replay of the command which originally produced it.
type undoReplayIntent struct {
	owner                             *session
	page                              *page
	focus                             navigationFocus
	workspace                         *workspaceRuntime
	store                             *sessionstate.Store
	binding                           *gitread.Binding
	guard                             cmdkernel.Guard
	command                           undoCommand
	before                            cmdkernel.Target
	action                            inverseAction
	plan                              inversePlan
	repositoryOnly, watchFocus, reads bool
	redo                              bool
	creating                          bool
	applied                           bool
	generation                        uint64
	outputID                          string
}

func undoOf(e *cmdexec.Execution) *undoReplayIntent { return cmdexec.ValueOf[undoReplayIntent](e) }

type undoHost struct {
	featureHost
	owner *session
}

func (h undoHost) Blocked(redo bool) string { _, reason := h.a.undoReady(h.owner, redo); return reason }
func (h undoHost) Replay(redo bool, args undo.Request) (feature.Intent[undo.Host], error) {
	v, err := h.a.resolveUndoReplay(redo, args)
	if err != nil {
		return nil, err
	}
	return coordinateUndo[undo.Host](h.a, v), nil
}

func (a *App) undoState(s *session) UIUndoState {
	return undoState(s).WithToken(a.commands.run, s.repo.Identity(), s.commandEpoch, s.undoRun.generation)
}
func (v *undoReplayIntent) businessTarget(a *App) cmdkernel.Target {
	t := undo.Target(v.owner.repo.Identity(), v.command)
	v.action.target(a, v.owner, v.command, &t)
	return t
}
func (a *App) resolveUndoReplay(redo bool, args undo.Request) (*undoReplayIntent, error) {
	s := a.current()
	if err := args.Resolve(a.closing, s != nil, func() string { return a.undoState(s).Token }); err != nil {
		return nil, err
	}
	c, reason := a.undoReady(s, redo)
	if reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if err := args.RequireStore(a.resume == nil || a.resume.blocked || a.resume.store == nil); err != nil {
		return nil, err
	}
	// Top has already detached the payload. Preserve the original page
	// snapshot validation before allocating any task or changing focus.
	if c.Closed != nil {
		saved, err := cloneCatalogPageReading(*c.Closed)
		if err != nil {
			return nil, err
		}
		c.Closed = &saved
	}
	v := &undoReplayIntent{owner: s, workspace: a.resume, store: a.resume.store, command: c, redo: redo}

	v.action, _ = inverseRegistry.Lookup(c.Kind)
	var err error
	v.plan, err = v.action.prepareInverse(a, v)
	if err != nil {
		return nil, err
	}
	if v.page == nil {
		return nil, fmt.Errorf("原逆向页面已关闭")
	}
	v.guard = undo.GuardFor(a.historyOwnerGuard(s, v.page), v.repositoryOnly)
	v.before = v.businessTarget(a)
	v.before.Owner = v.guard.Owner
	if v.reads {
		if a.win == nil && a.uiPost == nil {
			return nil, fmt.Errorf("此命令需要应用窗口")
		}
		v.binding, err = a.bindingForTask(a.executionForLocation(v.page.repo.Location()))
		if err != nil {
			return nil, err
		}
	}
	if v.watchFocus {
		v.focus = a.navigationFocus()
		if err := a.handoffCollaborationInput(s, s.current()); err != nil {
			return nil, err
		}
	}
	return v, nil
}

func (a *App) undoReplayGuard(v *undoReplayIntent) cmdkernel.Guard {
	if v == nil || v.owner == nil || a.closing || a.resume != v.workspace || a.resume.store != v.store || a.resume.blocked || !a.sessions.Contains(v.owner) {
		return cmdkernel.Guard{}
	}
	s := v.owner
	scope := undo.ReplayScope{WatchFocus: v.watchFocus, Creating: v.creating, Applied: v.applied, RepositoryOnly: v.repositoryOnly}
	g, ok := scope.Recheck(func() bool { return a.navigationFocus() == v.focus },
		func() bool { return findUndoPage(s, v.command.PageID) != nil },
		func() cmdkernel.Guard { return a.historyOwnerGuard(s, v.page) },
		func() bool { return findUndoPage(s, v.page.ID()) == v.page })
	if !ok || !v.guard.Matches(g) || v.generation != 0 && s.undoRun.current != v {
		return cmdkernel.Guard{}
	}
	if !s.undo.ReplayCurrent(v.redo, v.applied, v.command, v.before, func() cmdkernel.Target { return v.businessTarget(a) }) {
		return cmdkernel.Guard{}
	}
	return g
}

func (a *App) beginUndoReplay(v *undoReplayIntent) (feature.Start, error) {
	return feature.Start{Guard: v.guard, Target: v.before, Binding: v.binding}, nil
}
func (v *undoReplayIntent) release(e *cmdexec.Execution) {
	if s := v.owner; s != nil && s.undoRun.current == v {
		s.undoRun.current, s.undoRun.cancel, s.undoRun.busy = nil, nil, false
		if e.Kernel.Result.Status != "completed" {
			s.undoRun.notice = "逆向执行未完成，已发布的实际效果已保留"
		}
	}
	v.owner, v.page, v.workspace, v.store, v.binding = nil, nil, nil, nil, nil

	v.command, v.before, v.plan, v.action = undoCommand{}, cmdkernel.Target{}, nil, nil
}
func (a *App) undoReplayTaskGuard(v *undoReplayIntent, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	g := a.undoReplayGuard(v)
	if g.SourceEpoch == 0 || j.Seq != generation {
		return cmdkernel.Guard{}
	}
	for _, ref := range a.commandJobRefs() {
		if ref.owner == v.owner && ref.page == v.page && ref.job == j {
			g = a.historyOwnerGuard(v.owner, v.page)
			g.Requests = []cmdkernel.RequestFence{{Lane: "inverse", Generation: v.generation}, {Lane: ref.name, Generation: generation}}
			return g
		}
	}
	return cmdkernel.Guard{}
}

// Prepare the complete stack transition before a single model commit. A
// history publication includes the inverse in that same commit, so no handler
// invocation or intermediate input mutation can masquerade as inverse success.
func (a *App) prepareUndoMove(e *cmdexec.Execution, after cmdkernel.Target, swap func()) (cmdkernel.Effect, func(), error) {
	v := undoOf(e)
	if v == nil || v.applied || !v.guard.Matches(a.undoReplayGuard(v)) || a.commands.active != e || !e.Kernel.CheckContext() {
		return cmdkernel.Effect{}, nil, fmt.Errorf("原逆向目标或载荷已变化")
	}
	s, c := v.owner, v.command
	c.ID, v.outputID = undo.OutputID(c.ID, v.outputID, operation.Token)
	after.Owner = v.guard.Owner
	next, effect := s.undo.PrepareMove(v.redo, c, v.before, after)
	projection := undoProjectionOf(e)
	projection.moveOwner = s
	projection.queue = projection.queue.Moving(uint64(len(e.Kernel.Result.Receipts) + 1))
	move := func() {
		swap()
		s.undo = next
		v.command, v.applied = c, true
		s.undoRun.busy, s.undoRun.cancel, s.undoRun.notice = false, nil, ""
	}
	return effect, move, nil
}

func (a *App) persistUndoPublication(e *cmdexec.Execution) error {
	if err := a.checkpoint(true); err != nil {
		e.Fail("undo_save_failed", err.Error())
		a.reportError("保存逆向状态失败：" + err.Error())
		if task := a.commands.activeTask; task != nil && task.Execution == e {
			task.Override = "save-error"
		}
		return err
	}
	return nil
}

func (a *App) applyUndoReplay(e *cmdexec.Execution) error {
	v := undoOf(e)
	if v == nil || !v.guard.Matches(a.undoReplayGuard(v)) || undoProjectionOf(e) == nil {
		return fmt.Errorf("缺少正式逆向执行合同")
	}
	s := v.owner
	s.undoRun.generation++
	v.generation = s.undoRun.generation
	s.undoRun.current, s.undoRun.busy, s.undoRun.notice = v, true, ""
	return v.plan.applyInverse(a, e, v)
}

func (a *App) commitInverse(e *cmdexec.Execution, v *undoReplayIntent, after cmdkernel.Target, swap func()) error {
	fact, move, err := a.prepareUndoMove(e, after, swap)
	if err != nil {
		return err
	}
	if err := e.Kernel.Commit(a.undoReplayGuard(v), []cmdkernel.Effect{fact}, func() cmdkernel.StateToken { move(); return a.uiStateToken() }); err != nil {
		return err
	}
	if err := a.persistUndoPublication(e); err != nil {
		return err
	}
	if v.creating {
		a.restoreCommandPage(e, a.commands.activeTask, v.owner, v.page)
	}
	return nil
}
