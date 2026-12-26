package app

// Cross-feature coordination. Coordinate the guarded location with repository
// metadata, navigation and details.

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
	"xggit/internal/refname"
	"xggit/internal/searchterm"

	"github.com/egoist/mygo/ui"
)

// One fixed location intent and its required reads. Blame adds a source-line
// selection; reference/UI adapters share the same location/selection publisher.
type historyLocationIntent struct {
	latest, refreshScope                bool
	activate                            bool
	from                                *feature.Locate // What a feature asked for, when one did.
	origin                              *page
	focus                               navigationFocus
	target, reference, refKind, sideKey string
	searchInputs                        *cmdexec.Args
	owner                               *session
	source, history                     *page
	dormant                             *savedPage
	originGuard                         cmdkernel.Guard
	historyGuard                        cmdkernel.Guard
	oid                                 string
	refsVersion                         string
}

func locateOf(e *cmdexec.Execution) *historyLocationIntent {
	return cmdexec.ValueOf[historyLocationIntent](e)
}

func (a *App) liveLocationOrigin(v *historyLocationIntent) cmdkernel.Guard {
	if v == nil || v.owner == nil || v.source == nil {
		return cmdkernel.Guard{}
	}
	live := a.liveHistoryGuard(v.owner, v.source)
	if !v.originGuard.Matches(live) || v.source.repo.Location() != v.history.repo.Location() {
		return cmdkernel.Guard{}
	}
	if v.from != nil && !v.from.Live() {
		return cmdkernel.Guard{}
	}
	return live
}

func (a *App) beginHistoryLocation(v *historyLocationIntent) (feature.Start, error) {
	binding, err := a.bindingForTask(a.executionForLocation(v.source.repo.Location()))
	if err != nil {
		return feature.Start{}, err
	}
	target := cmdkernel.Target{Owner: v.originGuard.Owner, Reference: v.reference}
	if v.oid != "" {
		target.ObjectIDs = []string{v.oid}
	}
	if v.from != nil {
		target = v.from.Target
	}
	return feature.Start{Target: target, Guard: v.originGuard, Binding: binding}, nil
}
func (v *historyLocationIntent) release(e *cmdexec.Execution) {
	// Invalidating the source stops its in-flight destination read. Keep
	// the applied selection, but retire the old-version waiting snapshot.
	// This is cancellation cleanup, not a successful publication receipt.
	if e.Kernel.Result.Status == "canceled" && selectionOf(e) != nil {
		p := selectionOf(e).page
		if p != nil && p.detail.next.selected && historySelectionToken(p) == selectionOf(e).target.SelectionKey {
			commit, comparison := p.commit, p.Comparison
			p.clearCommitDetailsState("")
			setFileIdentity(p, gitread.File{})
			p.pageState = p.withCommit(commit).withComparison(comparison)
			p.info = p.info.WithNotice("读取已取消，请刷新重试")
		}
	}
	v.owner = nil
	v.source = nil
	v.origin = nil
	v.history = nil
	v.searchInputs = nil
	v.from = nil
	if selectionOf(e) != nil {
		selectionOf(e).owner = nil
		selectionOf(e).page = nil
		selectionOf(e).choice = nil
		selectionOf(e).chosen = nil
		selectionOf(e).reuse = nil
	}
}
func (a *App) newHistoryLocationExecution(result cmdexec.Result, v *historyLocationIntent) (*cmdexec.Execution, error) {
	w, err := a.beginHistoryLocation(v)
	if err != nil {
		return nil, err
	}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: w.Target, Guard: w.Guard, Binding: w.Binding})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() { v.release(e) }
	return e, nil
}

func (a *App) withLocationBinding(e *cmdexec.Execution, fn func()) {
	executor := e.Kernel.Binding.Executor()
	oldExecutor, oldBinding, oldSource := a.taskExecutor, a.taskBinding, a.taskSourceID
	a.taskExecutor, a.taskBinding, a.taskSourceID = &executor, e.Kernel.Binding, e.Kernel.Guard.Owner.SourceID
	defer func() { a.taskExecutor, a.taskBinding, a.taskSourceID = oldExecutor, oldBinding, oldSource }()
	fn()
}

func (a *App) applyHistoryLocation(e *cmdexec.Execution) error {
	v := locateOf(e)
	s, p := v.owner, v.history
	if v.from != nil {
		if err := e.Kernel.Commit(a.liveLocationOrigin(v), v.from.Effects, func() cmdkernel.StateToken {
			v.from.Install()
			return a.uiStateToken()
		}); err != nil {
			return err
		}
	} else if v.sideKey != "" || v.searchInputs != nil {
		before, after := e.Kernel.Result.Target.Clone(), e.Kernel.Result.Target.Clone()
		kind := "history.location.requested"
		if v.sideKey != "" {
			before.Reference = s.current().sidebar.Cursor()
			after.Reference = v.sideKey
			kind = "sidebar.cursor.applied"
		} else {
			before.Reference = v.source.timeline.Draft().Text()
		}
		if err := e.Kernel.Commit(a.liveLocationOrigin(v), []cmdkernel.Effect{{Kind: kind, Before: before, After: after}}, func() cmdkernel.StateToken {
			if v.sideKey != "" {
				a.installSidebarCursor(s, v.sideKey)
			}
			if v.searchInputs != nil {
				args := v.searchInputs
				if args.Query != nil {
					v.source.timeline = v.source.timeline.WithDraft(v.source.timeline.Draft().WithText(*args.Query))
				}
				if args.Kind != "" {
					v.source.timeline = v.source.timeline.WithDraft(v.source.timeline.Draft().WithKind(searchterm.Kind(args.Kind)))
				}
				if args.Regexp != nil {
					v.source.timeline = v.source.timeline.WithDraft(v.source.timeline.Draft().WithRegexp(*args.Regexp))
				}
			}
			return a.uiStateToken()
		}); err != nil {
			return err
		}
	}
	if v.activate {
		v.focus = a.navigationFocus()
		a.cancelKeyboardTransfer()
	}
	if v.from == nil && v.activate {
		a.navPending = navPending{}
	}
	for _, old := range a.commands.executions {
		if old != e && locateOf(old) != nil && locateOf(old).owner == s && locateOf(old).source == v.source && old.Kernel.Running() {
			a.cancelLocationExecution(old, "superseded", "new location requested")
		}
	}
	if v.activate {
		s.workJob.Stop()
	}
	v.source.locationJob.Stop()
	scope := p.appliedHistoryRange().Range
	q := scope.Query()
	// Preserve the old successful history until the prepared location is ready.
	if v.refreshScope {
		v.refsVersion = p.historyRefsVersion(s)
	} else {
		q = scope.Resolve(p.repo, s.refs, s.worktrees)
		if hasHistory(p) && !p.primaryJob.Busy && slices.Equal(p.timeline.Tips(), q.Tips) {
			for _, c := range p.timeline.All() {
				if c.OID == v.oid {
					return a.publishHistoryLocation(e, history.Located{KeepWindow: true, Commit: c}, false)
				}
			}
		}

	}
	scope = scope.Starting(q, a.historyBatchSize())
	snapshot, folds, r := p.historyIndex, p.timeline.Folds(), p.repo
	all, auto := a.prefs.HistoryBatch == 0, a.prefs.AutoHistoryLimit
	if hasHistory(p) && !v.refreshScope {
		p.primaryJob.Stop()
	}
	latest, refreshScope := v.latest, v.refreshScope
	target, wasHistory := v.oid, hasHistory(p)
	if target == "" {
		target = v.target
	}
	request := history.Location{Scope: scope, Index: snapshot, Folds: folds, Target: target, All: all, Latest: latest, Refresh: refreshScope, FromHistory: wasHistory, AutoLimit: auto}
	a.withLocationBinding(e, func() {
		a.taskRepo(&v.source.locationJob, r, "locate-commit", func(ctx context.Context) (func(), error) {
			prepared, outside, err := request.Read(ctx, r)
			if err != nil {
				return nil, err
			}
			return func() {
				if err := a.publishHistoryLocation(e, prepared, outside); err != nil && e.Kernel.Result.Error == nil {
					e.Fail("location_failed", err.Error())
				}
			}, nil
		})
	})
	return nil
}

// A scoped synchronous task allows a source-page command to commit a different
// page under that page's guard, without nesting public commands or fake Effects.
func (a *App) locationCommitTask(e *cmdexec.Execution, p *page, kind string, fn func(*cmdexec.Task) error) error {
	prior := a.commands.activeTask
	j := &cmdexec.Slot{Location: p.repo.Location(), SourceID: e.Kernel.Guard.Owner.SourceID, Binding: e.Kernel.Binding}
	if !a.trackUICommandTask(e, prior, j, kind, "", 0, 0) {
		return fmt.Errorf("无法登记定位提交")
	}
	task := j.Command
	a.commands.activeTask = task
	err := fn(task)
	a.commands.activeTask = prior
	if err != nil {
		task.Finish("failed")
	} else {
		task.Finish("ok")
	}
	return err
}

func (a *App) publishHistoryLocation(e *cmdexec.Execution, prepared history.Located, outside bool) error {
	v := locateOf(e)
	s, p := v.owner, v.history
	if !v.originGuard.Matches(a.liveLocationOrigin(v)) || !v.historyGuard.Matches(a.liveHistoryGuard(s, p)) {
		return fmt.Errorf("历史目标已失效")
	}
	// Prepare reveal/fold geometry on a detached page before the model swap.
	destination := p
	if outside {
		label := a.short(prepared.Commit.OID)
		if strings.HasPrefix(v.reference, "refs/") {
			label = refname.Label(v.reference)
		}
		destination = newPage(p.repo, "筛选外 · "+label, pagekind.Revision)
	}
	detached := *destination
	detached.timeline = detached.timeline.WithFolds(maps.Clone(destination.timeline.Folds()))
	detached.timeline = detached.timeline.WithoutSelection()
	if !prepared.KeepWindow {
		detached.timeline = detached.timeline.Accept(prepared.Commits, prepared.Layout)
	}
	if !revealCommit(&detached, prepared.Commit.OID) {
		return fmt.Errorf("定位结果中缺少目标提交")
	}
	// Returning to the same page after navigating away preserves the Git
	// result, but ends the original request's permission to move focus.
	originActive := v.activate && a.current() == s && s.current() == v.origin &&
		a.navigationFocus() == v.focus
	if v.refreshScope && (!originActive || a.workspacePanelOpen() || p.parkedReading() != v.dormant || p.primaryJob.Busy) {
		return fmt.Errorf("view_changed")
	}
	if v.refreshScope && p.historyRefsVersion(s) != v.refsVersion {
		return fmt.Errorf("view_changed")
	}
	metadata := prepared.Metadata
	if metadata != nil {
		if !v.refreshScope || outside || prepared.KeepWindow || !readtarget.SameRepository(p.repo, metadata.Repo) {
			return fmt.Errorf("view_changed")
		}
		if p.repo.Head == metadata.Repo.Head && p.repo.Branch == metadata.Repo.Branch &&
			slices.Equal(s.refs, metadata.Refs) && slices.Equal(s.worktrees, metadata.Worktrees) && slices.Equal(s.stashes, metadata.Stashes) {
			metadata = nil
		}
	}
	// Protect both activation and a visible destination updated without activation.
	if !outside && (!originActive || destination == v.origin) && !a.allowCommentPublication(s, p) {
		return fmt.Errorf("评论输入尚未交接")
	}
	opening, err := a.preparePageOpen(s, p, pageOpenPlan{destination: destination, create: outside, activate: originActive})
	if err != nil {
		return err
	}
	// A location task is guarded by the original history page even when it
	// creates a separate filtered-out page. Its Effect names that destination.
	e.Attach(&historySelectionIntent{owner: s, page: p})
	err = a.locationCommitTask(e, p, "publish-location", func(task *cmdexec.Task) error {
		before := a.historyTarget(s, p)
		after := before.Clone()
		after.ObjectIDs = []string{prepared.Commit.OID}
		after.DestinationPageID = destination.id
		live := a.typedTaskGuard(e, &cmdexec.Slot{}, 0)
		if metadata != nil {
			// The observed HEAD and reference counts belong to this location.
			// No independent refresh request or separate commit is made.
			old := a.lifecycleValue(s, p, p.repo, "open")
			fresh := a.lifecycleValue(s, p, metadata.Repo, "refreshed")
			old.Operation, fresh.Operation = e.Result.CommandID, e.Result.CommandID
			fresh.References, fresh.Worktrees, fresh.Stashes = len(metadata.Refs), len(metadata.Worktrees), len(metadata.Stashes)
			feature.LifecycleFact.Set(&before, &old)
			feature.LifecycleFact.Set(&after, &fresh)
		}
		return task.Kernel.Commit(live, []cmdkernel.Effect{{Kind: "history.location.applied", Before: before, After: after}}, func() cmdkernel.StateToken {
			opening.install()
			if originActive {
				// Carry the explicit navigation into its destination's selection receipt.
				v.focus = a.navigationFocus()
			}
			if outside {
				destination.notice = "此页显示目标提交及其祖先；原历史筛选条件已保留。"
			}
			if !prepared.KeepWindow {
				if metadata != nil {
					s.installPageMetadata(destination, *metadata)
				}
				destination.installHistoryRange(prepared.Query, prepared.Index, destination.historyBaseline(s), destination.timeline.Draft())
				destination.timeline = destination.timeline.WithStart(prepared.Query.Skip)
				destination.timeline = destination.timeline.WithCanFold(prepared.CanFold)
				destination.timeline = destination.timeline.WithMore(prepared.Index != nil && prepared.Query.Skip+len(prepared.Commits) < prepared.Index.Len())
			}
			if v.latest || v.dormant != nil && !outside {
				destination.info = destination.info.WithFocused(false)
				destination.info = destination.info.WithHidden(false)
				destination.compare = destination.compare.WithOnly(false)
			}
			destination.primaryReady = true
			if v.dormant != nil && !outside {
				destination.dropReading()
			}
			destination.timeline = destination.timeline.WithRowsOf(detached.timeline)
			destination.timeline = destination.timeline.WithFolds(detached.timeline.Folds())
			destination.primary.clear()
			destination.reopenFile("")
			return a.uiStateToken()
		})
	})
	if err != nil {
		return err
	}
	intent, err := a.resolveHistorySelection(cmdexec.Args{Repository: s.repo.Identity(), Page: destination.id, Mode: "replace", Commits: []string{prepared.Commit.OID}, Cursor: prepared.Commit.OID})
	if err != nil {
		return err
	}
	// A history.select producer has a different command/root target from
	// blame.open. Its reuse candidate is not an admitted cross-command lease.
	intent.reuse = nil
	e.Attach(intent)
	err = a.locationCommitTask(e, destination, "select-located-commit", func(*cmdexec.Task) error { return a.applyHistorySelection(e, selectionOf(e)) })
	if err == nil {
		destination.revealHistoryRow(destination.timeline.Row(), ui.Center)
	}
	return err
}

func (a *App) cancelLocationPageCommands(p *page) {
	for _, e := range a.commands.executions {
		if locateOf(e) == nil || (locateOf(e).source != p && locateOf(e).origin != p) || !e.Kernel.Running() {
			continue
		}
		a.cancelLocationExecution(e, "page_closed", "source page closed")
	}
}

func stopLegacyLocation(s *session) {
	if s.locateJob.Command == nil || locateOf(s.locateJob.Command.Execution) == nil {
		s.locateJob.Stop()
	}
}
