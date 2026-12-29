package app

// Cross-feature coordination. Coordinate the guarded location with repository metadata,
// navigation and details.

import (
	"context"
	"fmt"
	"xggit/internal/preferences"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"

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
	searchInputs                        *history.Plan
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
		if p != nil && p.detail.Next().Selected && historySelectionToken(p) == selectionOf(e).target.SelectionKey {
			commit, comparison := p.Commit(), p.Comparison()
			p.clearCommitDetailsState("")
			setFileIdentity(p, gitread.File{})
			p.installPageState(p.WithCommit(commit).WithComparison(comparison))
			p.installDetailState(p.info.WithNotice("读取已取消，请刷新重试"))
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
	k, err := cmdexec.StartKernel(result, cmdkernel.Start{Target: w.Target, Guard: w.Guard, Binding: w.Binding})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() { v.release(e) }
	return e, nil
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
		original := v.source.timeline.Draft().Text()
		if v.sideKey != "" {
			original = s.current().sidebar.Cursor()
		}
		event := history.LocationInput(e.Kernel.Result.Target, v.sideKey, original)
		if err := e.Kernel.Commit(a.liveLocationOrigin(v), []cmdkernel.Effect{event}, func() cmdkernel.StateToken {
			if v.sideKey != "" {
				a.installSidebarCursor(s, v.sideKey)
			}
			if v.searchInputs != nil {
				v.source.timeline = v.source.timeline.WithLocationDraft(*v.searchInputs)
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
		a.cancelPendingNavigation()
	}
	for _, old := range a.commands.All() {
		if old != e && locateOf(old) != nil && locateOf(old).owner == s && locateOf(old).source == v.source && old.Kernel.Running() {
			a.cancelLocationExecution(old, "superseded", "new location requested")
		}
	}
	if v.activate {
		s.stopWorktreeRead()
	}
	v.source.stopLocationRead()
	if v.refreshScope {
		v.refsVersion = p.historyRefsVersion(s)
	}
	options := history.LocationInputState{Target: v.target, OID: v.oid, Kind: p.Kind(), Busy: p.primaryJob.Busy, Latest: v.latest, Refresh: v.refreshScope, All: a.prefs.HistoryBatch == 0, PageSize: preferences.HistoryPageSize(a.prefs.HistoryBatch), AutoLimit: a.prefs.AutoHistoryLimit}
	r := p.repo
	request, cached := p.timeline.PrepareLocation(options, r, s.refs, s.worktrees, p.historyIndex)
	if cached != nil {
		return a.publishHistoryLocation(e, *cached, false)
	}
	if options.StopPrimary() {
		p.stopPrimaryRead()
	}
	a.withLocationBinding(e, func() {
		a.taskRepo(v.source.locationReadSlot(), r, "locate-commit", func(ctx context.Context) (func(), error) {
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

func (a *App) publishHistoryLocation(e *cmdexec.Execution, prepared history.Located, outside bool) error {
	v := locateOf(e)
	s, p := v.owner, v.history
	if !v.originGuard.Matches(a.liveLocationOrigin(v)) || !v.historyGuard.Matches(a.liveHistoryGuard(s, p)) {
		return fmt.Errorf("历史目标已失效")
	}
	// Prepare reveal/fold geometry on a detached page before the model swap.
	destination := p
	if outside {
		destination = newPage(p.repo, prepared.OutsideTitle(v.reference, a.short), pagekind.Revision)
	}
	preview, err := destination.timeline.PreviewLocation(prepared)
	if err != nil {
		return err
	}
	// Returning to the same page after navigating away preserves the Git
	// result, but ends the original request's permission to move focus.
	originActive := v.activate && a.current() == s && s.current() == v.origin &&
		a.navigationFocus() == v.focus
	check := history.LocationCheck{Refresh: v.refreshScope, Outside: outside, Latest: v.latest, Dormant: v.dormant != nil, Active: originActive}
	if v.refreshScope {
		check.Panel, check.SameSnapshot, check.Busy = a.workspacePanelOpen(), p.parkedReading() == v.dormant, p.primaryJob.Busy
	}
	if err := check.Validate(func() bool { return p.historyRefsVersion(s) == v.refsVersion }); err != nil {
		return err
	}
	metadata, err := check.UpdatedMetadata(prepared, p.repo, s.refs, s.worktrees, s.stashes)
	if err != nil {
		return err
	}
	if check.Handoff(destination == v.origin) && !a.allowCommentPublication(s, p) {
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
		before, after := prepared.Targets(a.historyTarget(s, p), destination.ID())
		live := a.typedTaskGuard(e, &cmdexec.Slot{}, 0)
		if metadata != nil {
			// The observed HEAD and reference counts belong to this location.
			// No independent refresh request or separate commit is made.
			old := a.lifecycleValue(s, p, p.repo, "open")
			fresh := a.lifecycleValue(s, p, metadata.Repo, "refreshed")
			before, after = history.WithMetadata(before, after, old, fresh, e.Result.CommandID, metadata)
		}
		return task.Kernel.Commit(live, []cmdkernel.Effect{{Kind: "history.location.applied", Before: before, After: after}}, func() cmdkernel.StateToken {
			opening.install()
			if originActive {
				// Carry the explicit navigation into its destination's selection receipt.
				v.focus = a.navigationFocus()
			}
			if outside {
				destination.installPageState(destination.WithNotice("此页显示目标提交及其祖先；原历史筛选条件已保留。"))
			}
			if !prepared.KeepWindow {
				if metadata != nil {
					s.installPageMetadata(destination, *metadata)
				}
				destination.installHistoryRange(prepared.Query, prepared.Index, destination.historyBaseline(s), destination.timeline.Draft())
				destination.timeline = destination.timeline.LocationWindow(prepared)
			}
			if check.ShowDetail() {
				destination.installDetailState(destination.info.WithFocused(false))
				destination.installDetailState(destination.info.WithHidden(false))
				destination.installComparisonState(destination.compare.WithOnly(false))
			}
			destination.markPrimaryReady()
			if check.RestoreDetail() {
				destination.installPendingDetail(destination.detail.DropReading())
			}
			destination.timeline = destination.timeline.LocationRows(preview)
			destination.installLocatedReading()
			return a.uiStateToken()
		})
	})
	if err != nil {
		return err
	}
	intent, err := a.resolveHistorySelection(prepared.Selection(s.repo.Identity(), destination.ID()))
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
	for _, e := range a.commands.All() {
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
