package app

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/favorites"
	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/sessionstate"
)

// An inverse owns the exact stored payload and stack endpoint, not a log line
// or a replay of the command which originally produced it.
type undoReplayIntent struct {
	owner      *session
	page       *page
	focus      navigationFocus
	workspace  *workspaceRuntime
	store      *sessionstate.Store
	binding    *gitread.Binding
	guard      cmdkernel.Guard
	command    undoCommand
	before     cmdkernel.Target
	target     filterState
	query      gitread.Query
	redo       bool
	creating   bool
	applied    bool
	generation uint64
	outputID   string
}

func undoOf(e *cmdexec.Execution) *undoReplayIntent { return cmdexec.ValueOf[undoReplayIntent](e) }

func cloneUndoPayload(c undoCommand) (undoCommand, error) {
	c.origin, c.latest, c.group = cloneUndoReference(c.origin), cloneUndoReference(c.latest), cloneUndoGroup(c.group)
	clone := func(v filterState) filterState {
		v.Context = slices.Clone(v.Context)
		v.Query = cloneUIQuery(v.Query)
		v.Included, v.Hidden = maps.Clone(v.Included), maps.Clone(v.Hidden)
		return v
	}
	c.before, c.after = clone(c.before), clone(c.after)
	if c.closed != nil {
		v, err := cloneCatalogPageReading(*c.closed)
		if err != nil {
			return undoCommand{}, err
		}
		c.closed = &v
	}
	return c, nil
}

func (a *App) undoState(s *session) UIUndoState {
	v := undoState(s)
	v.Token = cmdkernel.Key([]any{a.commands.run, s.repo.Identity(), s.commandEpoch, s.undo.generation, v.Digest, v.Busy})
	return v
}

func (a *App) resolveUndoReplay(id string, args cmdexec.Args) (*undoReplayIntent, error) {
	if !undoReplayCommand(id) || a.closing {
		return nil, fmt.Errorf("缺少正式逆向命令合同")
	}
	s := a.current()
	if s == nil || args.Repository != "" && !a.catalogSessionMatches(s, args.Repository) {
		return nil, fmt.Errorf("原逆向仓库已变化")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.undoState(s).Token {
		return nil, fmt.Errorf("逆向栈已变化，请重新查询")
	}
	redo := id == "history.redo"
	c, reason := a.undoReady(s, redo)
	if reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if a.resume == nil || a.resume.blocked || a.resume.store == nil {
		return nil, fmt.Errorf("会话状态存储不可用，原逆向栈已保留")
	}
	c, err := cloneUndoPayload(c)
	if err != nil {
		return nil, err
	}
	v := &undoReplayIntent{owner: s, workspace: a.resume, store: a.resume.store, command: c, redo: redo}
	v.page = findUndoPage(s, c.pageID)
	if c.kind == "favorite" {
		v.page = s.pages.At(0) // Only an identity anchor; favorite does not own a page.
	}
	if c.kind == "close-page" && !redo {
		saved, cloneErr := cloneCatalogPageReading(*c.closed)
		if cloneErr != nil {
			return nil, cloneErr
		}
		r := gitread.Placeholder(saved.Path)
		r.Common, r.Endpoint = s.repo.Common, s.repo.Endpoint
		v.page = newPage(r, saved.Title, saved.Kind)
		applyPageInputs(v.page, saved)
		v.page.awaitRestore(&saved)
		v.creating = true
	}
	if v.page == nil {
		return nil, fmt.Errorf("原逆向页面已关闭")
	}
	v.guard = a.historyOwnerGuard(s, v.page)
	if c.kind == "favorite" {
		v.guard.Owner.PageID, v.guard.PageIncarnation = "", 0
	}
	v.before = a.undoBusinessTarget(s, c)
	v.before.Owner = v.guard.Owner
	if c.kind == "filter" || c.kind == "scope" || v.creating {
		if a.win == nil && a.uiPost == nil {
			return nil, fmt.Errorf("此命令需要应用窗口")
		}
	}
	if c.kind == "filter" || c.kind == "scope" {
		v.target = c.before
		if redo {
			v.target = c.after
		}
		planned := *v.page
		planned.timeline = planned.timeline.WithIncluded(v.target.Included).WithHidden(v.target.Hidden)
		planned.timeline = planned.timeline.WithReferenceMode(v.target.ReferenceMode)
		v.query = cloneUIQuery(v.target.Query)
		if c.kind == "scope" {
			v.query = v.page.timeline.Query()
		}
		v.query.Skip, v.query.Limit = 0, a.historyBatchSize()
		if !v.page.dynamicReferences() {
			v.query.Tips = slices.Clone(v.page.timeline.Tips())
		} else {
			v.query.Tips = s.tips(&planned)
		}
	}
	if c.kind == "filter" || c.kind == "scope" || v.creating {
		v.binding, err = a.bindingForTask(a.executionForLocation(v.page.repo.Location()))
		if err != nil {
			return nil, err
		}
	}
	if c.kind == "close-page" {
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
	if v.command.kind == "close-page" && !v.applied {
		if a.navigationFocus() != v.focus || v.creating && findUndoPage(s, v.command.pageID) != nil {
			return cmdkernel.Guard{}
		}
	}
	g := a.historyOwnerGuard(s, v.page)
	if v.command.kind == "favorite" {
		g.Owner.PageID, g.PageIncarnation = "", 0
	} else if !(v.creating && !v.applied) && findUndoPage(s, v.page.id) != v.page {
		return cmdkernel.Guard{}
	}
	if !v.guard.Matches(g) || v.generation != 0 && s.undo.current != v {
		return cmdkernel.Guard{}
	}
	stack := s.undo.past
	if v.redo != v.applied {
		stack = s.undo.future
	}
	if len(stack) == 0 || !sameUndoPayload(stack[len(stack)-1], v.command) || !sameUndoGroup(stack[len(stack)-1].group, v.command.group) {
		return cmdkernel.Guard{}
	}
	if !v.applied && undoFact.In(a.undoBusinessTarget(s, v.command)).StateKey != undoFact.In(v.before).StateKey {
		return cmdkernel.Guard{}
	}
	return g
}

func sameUndoGroup(a, b *undoGroup) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func (a *App) newUndoReplayExecution(result cmdexec.Result, v *undoReplayIntent) (*cmdexec.Execution, error) {
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: v.guard, Target: v.before, Binding: v.binding})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() {
		if s := v.owner; s != nil && s.undo.current == v {
			s.undo.current, s.undo.cancel, s.undo.busy = nil, nil, false
			if k.Result.Status != "completed" {
				s.undo.notice = "逆向执行未完成，已发布的实际效果已保留"
			}
		}
		v.owner, v.page, v.workspace, v.store, v.binding = nil, nil, nil, nil, nil
		v.command, v.before, v.target, v.query = undoCommand{}, cmdkernel.Target{}, filterState{}, gitread.Query{}
	}
	return e, nil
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
	if c.id == "" {
		if v.outputID == "" {
			v.outputID = operation.Token()
		}
		c.id = v.outputID
	}
	before := v.before.Clone()
	after.Owner, before.Owner = v.guard.Owner, v.guard.Owner
	undoFact.In(before).EntryID, undoFact.In(after).EntryID = c.id, c.id
	undoFact.In(before).Origin, undoFact.In(after).Origin = cloneUndoReference(c.origin), cloneUndoReference(c.origin)
	undoFact.In(before).Past, undoFact.In(before).Future = len(s.undo.past), len(s.undo.future)
	undoFact.In(after).Past, undoFact.In(after).Future = undoFact.In(before).Past-1, undoFact.In(before).Future+1
	undoFact.In(before).Position, undoFact.In(after).Position = "past", "future"
	kind := "undo.applied"
	if v.redo {
		kind = "redo.applied"
		undoFact.In(before).Position, undoFact.In(after).Position = "future", "past"
		undoFact.In(after).Past, undoFact.In(after).Future = undoFact.In(before).Past+1, undoFact.In(before).Future-1
	}
	undoProjectionOf(e).moveOwner, undoProjectionOf(e).moveSequence = s, uint64(len(e.Kernel.Result.Receipts)+1)
	move := func() {
		swap()
		if v.redo {
			s.undo.future = s.undo.future[:len(s.undo.future)-1]
			s.undo.past = append(s.undo.past, c)
		} else {
			s.undo.past = s.undo.past[:len(s.undo.past)-1]
			s.undo.future = append(s.undo.future, c)
		}
		v.command, v.applied = c, true
		s.undo.busy, s.undo.cancel, s.undo.notice = false, nil, ""
	}
	return cmdkernel.Effect{Kind: kind, Before: before, After: after}, move, nil
}

func (a *App) persistUndoPublication(e *cmdexec.Execution) error {
	if err := a.checkpoint(true); err != nil {
		e.Fail("undo_save_failed", err.Error())
		a.error = "保存逆向状态失败：" + err.Error()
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
	s, p, c := v.owner, v.page, v.command
	s.undo.generation++
	v.generation = s.undo.generation
	s.undo.current, s.undo.busy, s.undo.notice = v, true, ""
	if c.kind == "filter" || c.kind == "scope" {
		s.undo.cancel = func() { p.primaryJob.Stop() }
		a.historyMode(s, p, false, a.prefs.HistoryBatch == 0, v.query)
		return nil
	}
	after := v.before.Clone()
	swap := func() {}
	switch c.kind {
	case "favorite":
		kind := "undo.applied"
		if v.redo {
			kind = "redo.applied"
		}
		if err := e.Kernel.RequireEffects(kind); err != nil {
			return err
		}
		xs := slices.Clone(a.prefs.Stars[s.repo.Identity()])
		i, present := bookmark.Index(xs, c.bookmark), c.wasStarred
		if v.redo {
			present = !present
		}
		if present {
			xs = slices.Insert(xs, min(c.starIndex, len(xs)), c.bookmark)
		} else {
			xs = slices.Delete(xs, i, i+1)
		}
		stored := a.prefs
		stored.Stars = maps.Clone(a.prefs.Stars)
		stored.Stars[s.repo.Identity()] = xs
		if err := a.persistUndoFavorite(e, stored); err != nil {
			return err
		}
		favorites.FavoriteFact.Set(&after, favorites.Describe(xs, c.bookmark))
		undoFact.In(after).StateKey = favorites.FavoriteFact.In(after).Key
		swap = func() { a.prefs.Stars = stored.Stars }
	case "close-page":
		next := a.workspaceTabs(s)
		if v.redo {
			next = next.closePage(p)
		} else {
			next = next.reopenPage(p, c.index)
		}
		workspaceFact.Set(&after, next.value(a, s, p))
		undoFact.In(after).StateKey = cmdkernel.Key(workspaceFact.In(after).PageOpen)
		swap = func() {
			if v.redo {
				a.retirePage(s, p)
			}
			next.install(a)
		}
	default:
		return fmt.Errorf("逆向载荷无效或不支持")
	}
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
		a.restoreCommandPage(e, a.commands.activeTask, s, p)
	}
	return nil
}

func (a *App) prepareUndoHistoryPublication(e *cmdexec.Execution, p *page) (cmdkernel.Effect, func(), error) {
	v := undoOf(e)
	if v == nil || v.page != p || v.applied || v.command.kind != "filter" && v.command.kind != "scope" {
		return cmdkernel.Effect{}, nil, fmt.Errorf("缺少逆向历史发布合同")
	}
	after := v.before.Clone()
	if v.command.kind == "scope" {
		scope := referenceScopeValue(v.target.Included, v.target.Hidden, v.target.ReferenceMode)
		referenceScopeFact.Set(&after, &scope)
		undoFact.In(after).StateKey = scope.Key
	} else {
		undoFact.In(after).StateKey = cmdkernel.Key(v.target)
	}
	return a.prepareUndoMove(e, after, func() {})
}

func installUndoHistoryState(v *undoReplayIntent) {
	if v.command.kind == "filter" {
		installFilter(v.owner, v.page, v.target)
	} else {
		v.page.timeline = v.page.timeline.WithIncluded(cloneFlags(v.target.Included)).WithHidden(cloneFlags(v.target.Hidden))
		v.page.timeline = v.page.timeline.WithReferenceMode(v.target.ReferenceMode)
	}
}

// The settings file and inverse stack form a recoverable pair. A pending
// snapshot stores values only; restart never invokes this handler or any task.
func (a *App) persistUndoFavorite(e *cmdexec.Execution, stored prefs) error {
	v := undoOf(e)
	if v == nil || a.resume != v.workspace || a.resume == nil || a.resume.store != v.store {
		return fmt.Errorf("原逆向存储已变化")
	}
	pair, err := a.preparePairedPreferenceSnapshot(stored)
	if err != nil {
		return err
	}
	index := a.sessions.IndexOf(v.owner)
	if index < 0 || index >= len(pair.after.Sessions) {
		return fmt.Errorf("original inverse session missing from snapshot")
	}
	c := v.command
	if c.id == "" {
		if v.outputID == "" {
			v.outputID = operation.Token()
		}
		c.id = v.outputID
	}
	c.latest = nil // A not-yet-published receipt is never invented for recovery.
	next := &pair.after.Sessions[index]
	if v.redo {
		next.Redo = next.Redo[:len(next.Redo)-1]
		next.Undo = append(next.Undo, savedUndoFrom(c))
	} else {
		next.Undo = next.Undo[:len(next.Undo)-1]
		next.Redo = append(next.Redo, savedUndoFrom(c))
	}
	markPairedSequenceEffect(&pair.after, e.Result)
	return a.writePairedPreferenceSnapshot(pair)
}
