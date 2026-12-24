package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"xggit/internal/historyread"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// One fixed location intent and its required reads. Blame adds a source-line
// selection; reference/UI adapters share the same location/selection publisher.
type historyLocationIntent struct {
	latest, refreshScope                bool
	activate                            bool
	blame                               bool
	origin                              *page
	focus                               navigationFocus
	target, reference, refKind, sideKey string
	searchInputs                        *cmdexec.Args
	owner                               *session
	source, history                     *page
	dormant                             *savedPage
	originGuard                         cmdkernel.Guard
	historyGuard                        cmdkernel.Guard
	revision, path, oid                 string
	refsVersion                         string
	row, line                           int
	sourceGeneration                    uint64
}

func locateOf(e *cmdexec.Execution) *historyLocationIntent {
	return cmdexec.ValueOf[historyLocationIntent](e)
}

func (a *App) liveLocationOrigin(v *historyLocationIntent) cmdkernel.Guard {
	if v == nil || v.owner == nil || v.source == nil {
		return cmdkernel.Guard{}
	}
	live := a.liveHistoryGuard(&historySelectionIntent{owner: v.owner, page: v.source})
	p := v.source
	if !v.originGuard.Matches(live) || v.source.repo.Location() != v.history.repo.Location() {
		return cmdkernel.Guard{}
	}
	if v.blame && (p.sourceRev != v.revision || p.currentPath != v.path || p.historyJob.Seq != v.sourceGeneration || v.row >= len(p.blame.Lines()) || p.blame.Lines()[v.row].OID != v.oid || p.blame.Lines()[v.row].Line != v.line) {
		return cmdkernel.Guard{}
	}
	return live
}

// guardedIntent is a prepared target whose command reads in the background.
type guardedIntent interface {
	// taskGuard describes the live state a result must still match.
	taskGuard(a *App, generation uint64) cmdkernel.Guard
}

func (a *App) typedTaskGuard(e *cmdexec.Execution, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	if collaborationOf(e) != nil {
		v := collaborationOf(e)
		if j != &v.page.sourceJob {
			return cmdkernel.Guard{}
		}
		g := a.liveOpenPageGuard(v.owner, v.page)
		g.Requests = []cmdkernel.RequestFence{{Lane: "collaboration-source", Generation: generation}}
		return g
	}
	if undoOf(e) != nil {
		return a.undoReplayTaskGuard(undoOf(e), j, generation)
	}
	if sharedProfileOf(e) != nil {
		return a.sharedProfileTaskGuard(sharedProfileOf(e), j, generation)
	}
	if configurationOf(e) != nil {
		v := configurationOf(e)
		expected := &a.git.job
		if v.id == "repo.ssh.probe" {
			expected = &a.sshProbe
		}
		if j != expected || generation != v.generation {
			return cmdkernel.Guard{}
		}
		return a.executionConfigurationGuard(v)
	}
	if themeImportOf(e) != nil {
		return a.themeImportGuard(themeImportOf(e))
	}
	if auxiliaryOf(e) != nil {
		if v := auxiliaryOf(e).updateRecovery; v != nil {
			return a.updateRecoveryTaskGuard(v, j, generation)
		}
		if v := auxiliaryOf(e).updateInstall; v != nil {
			return a.updateInstallTaskGuard(v, j, generation)
		}
		if v := auxiliaryOf(e).updateCheck; v != nil {
			return a.updateCheckTaskGuard(v, j, generation)
		}
		if v := auxiliaryOf(e).logMaintenance; v != nil {
			return a.diagnosticMaintenanceTaskGuard(v, j, generation)
		}
		if v := auxiliaryOf(e).logRead; v != nil {
			return a.diagnosticReadTaskGuard(v, j, generation)
		}
		return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "auxiliary-job", Generation: generation}}}
	}
	if v := clipboardOf(e); v != nil {
		guard := a.liveOpenPageGuard(v.owner, v.page)
		guard.Requests = []cmdkernel.RequestFence{{Lane: "commit-info", Generation: generation}}
		return guard
	}
	if exportOf(e) != nil {
		return a.fileExportGuard(exportOf(e))
	}
	if lifecycleOf(e) != nil {
		return a.readLifecycleGuard(e, j, generation)
	}
	if tagOf(e) != nil {
		return a.tagReadGuard(tagOf(e), &generation)
	}
	if directoryOf(e) != nil {
		return a.directoryGuard(directoryOf(e), &generation)
	}
	if v, ok := e.Intent.(guardedIntent); ok {
		return v.taskGuard(a, generation)
	}
	if fileOf(e) != nil {
		return a.fileSelectionGuard(fileOf(e), &generation)
	}
	if locateOf(e) != nil {
		v := locateOf(e)
		if !v.originGuard.Matches(a.liveLocationOrigin(v)) {
			return cmdkernel.Guard{}
		}
		if j == &v.source.locationJob {
			g := a.liveHistoryGuard(&historySelectionIntent{owner: v.owner, page: v.history})
			if g.Owner.PageID == "" {
				return g
			}
			g.Requests = []cmdkernel.RequestFence{{Lane: "selection", Generation: v.history.selected.revision}, {Lane: "history", Generation: v.history.historyJob.Seq}, {Lane: "job", Generation: generation}}
			return g
		}
	}
	return a.historyReadGuard(e, generation)
}

func (a *App) newHistoryLocationExecution(result cmdexec.Result, v *historyLocationIntent) (*cmdexec.Execution, error) {
	binding, err := a.bindingForTask(a.executionForLocation(v.source.repo.Location()))
	if err != nil {
		return nil, err
	}
	target := cmdkernel.Target{Owner: v.originGuard.Owner, Path: v.path, Revision: v.revision, Line: v.line, Reference: v.reference}
	if v.oid != "" {
		target.ObjectIDs = []string{v.oid}
	}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: target, Guard: v.originGuard, Binding: binding})
	if err != nil {
		return nil, err
	}
	e := &cmdexec.Execution{Result: result, Kernel: k, Intent: v}
	k.OnTerminal = func() {
		// Invalidating the source stops its in-flight destination read. Keep
		// the applied selection, but retire the old-version waiting snapshot.
		// This is cancellation cleanup, not a successful publication receipt.
		if k.Result.Status == "canceled" && selectionOf(e) != nil {
			p := selectionOf(e).page
			if p != nil && p.detail.next.selected && historySelectionToken(p) == selectionOf(e).target.SelectionKey {
				commit, comparison := p.commit, p.comparison
				p.clearCommitDetailsState("")
				setFileIdentity(p, gitread.File{})
				p.commit, p.comparison = commit, comparison
				p.message = "读取已取消，请刷新重试"
			}
		}
		v.owner = nil
		v.source = nil
		v.origin = nil
		v.history = nil
		v.searchInputs = nil
		if selectionOf(e) != nil {
			selectionOf(e).owner = nil
			selectionOf(e).page = nil
			selectionOf(e).ids = nil
			selectionOf(e).chosen = nil
			selectionOf(e).reuse = nil
		}
	}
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
	if v.blame {
		before := e.Kernel.Result.Target.Clone()
		before.Line = v.source.blame.SelectedLine()
		before.ObjectIDs = nil
		if line, ok := v.source.blame.Selected(); ok {
			before.ObjectIDs = []string{line.OID}
		}
		err := e.Kernel.Commit(a.liveLocationOrigin(v), []cmdkernel.Effect{{Kind: "blame.line.selected", Before: before, After: e.Kernel.Result.Target}}, func() cmdkernel.StateToken { v.source.blame.Select(v.row); return a.uiStateToken() })
		if err != nil {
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
			before.Reference = v.source.draft.Text()
		}
		if err := e.Kernel.Commit(a.liveLocationOrigin(v), []cmdkernel.Effect{{Kind: kind, Before: before, After: after}}, func() cmdkernel.StateToken {
			if v.sideKey != "" {
				rows := a.sideRows(s)
				s.current().sidebarRows = rows
				for i, r := range rows {
					if sidebarRowKey(r) == v.sideKey {
						s.current().sideCursor = i
						s.current().sidebar = s.current().sidebar.WithCursor(v.sideKey)
						break
					}
				}
			}
			if v.searchInputs != nil {
				args := v.searchInputs
				if args.Query != nil {
					v.source.draft = v.source.draft.WithText(*args.Query)
				}
				if args.Kind != "" {
					v.source.draft = v.source.draft.WithKind(commandSearchKind(args.Kind))
				}
				if args.Regexp != nil {
					v.source.draft = v.source.draft.WithRegexp(*args.Regexp)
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
	if !v.blame && v.activate {
		a.navPending = nil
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
	scope := p.appliedHistoryRange()
	// Preserve the old successful history until the prepared location is ready.
	if v.refreshScope {
		v.refsVersion = p.historyRefsVersion(s)
	} else {
		q := scope.resolve(s, p.repo)
		if hasHistory(p) && !p.historyJob.Busy && slices.Equal(p.query.Tips, q.Tips) {
			for _, c := range p.commits {
				if c.OID == v.oid {
					return a.publishHistoryLocation(e, locatedHistory{keepWindow: true, commit: c, commits: p.commits, layout: p.graph, query: p.query, index: p.historyIndex, canFold: p.canFold, position: 0}, false)
				}
			}
		}
		scope.query = q
	}
	scope = scope.detached()
	scope.query.Skip, scope.query.Limit = 0, a.historyBatchSize()
	snapshot, folds, r := p.historyIndex, maps.Clone(p.folds), p.repo
	all, auto := a.prefs.HistoryBatch == 0, a.prefs.AutoHistoryLimit
	if hasHistory(p) && !v.refreshScope {
		p.historyJob.Stop()
	}
	latest, refreshScope := v.latest, v.refreshScope
	target, wasHistory := v.oid, hasHistory(p)
	if target == "" {
		target = v.target
	}
	a.withLocationBinding(e, func() {
		a.taskRepo(&v.source.locationJob, r, "locate-commit", func(ctx context.Context) (func(), error) {
			q := scope.query
			var metadata *historyread.Repository
			if refreshScope {
				fresh, err := gitread.Open(ctx, r.Location())
				if err != nil {
					return nil, err
				}
				if fresh.Identity() != r.Identity() {
					return nil, fmt.Errorf("仓库来源已变化")
				}
				q, metadata, err = scope.refreshed(ctx, fresh)
				if err != nil {
					return nil, err
				}
				r = fresh
				snapshot = nil
			}
			if latest {
				cs, _, index, err := historyread.Indexed(ctx, r, q, false, nil)
				if err != nil {
					return nil, err
				}
				if len(cs) == 0 {
					return nil, fmt.Errorf("no_matches")
				}
				layout := graph.Build(cs, folds)
				can := map[string]bool{}
				idx := graph.NewFoldIndex(cs)
				for _, c := range cs {
					if len(c.Parents) == 2 {
						can[c.OID] = idx.CanFold(c.OID)
					}
				}
				prepared := locatedHistory{metadata: metadata, commit: cs[0], index: index, query: q, commits: cs, layout: layout, canFold: can}
				return func() {
					if err := a.publishHistoryLocation(e, prepared, false); err != nil && e.Kernel.Result.Error == nil {
						e.Fail("location_failed", err.Error())
					}
				}, nil
			}
			prepared, err := prepareHistoryLocation(ctx, r, target, q, snapshot, folds)
			if err != nil {
				return nil, err
			}
			outside := prepared.position < 0 || !wasHistory
			if outside {
				q := gitread.Query{Tips: []string{prepared.commit.OID}, Limit: q.Limit}
				cs, _, index, err := historyread.Indexed(ctx, r, q, all, nil, auto)
				if err != nil {
					return nil, err
				}
				prepared.query, prepared.commits, prepared.index = q, cs, index
				prepared.layout = graph.Build(cs, nil)
				prepared.canFold = map[string]bool{}
				idx := graph.NewFoldIndex(cs)
				for _, c := range cs {
					if len(c.Parents) == 2 {
						prepared.canFold[c.OID] = idx.CanFold(c.OID)
					}
				}
			} else {
				prepared.metadata = metadata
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

func (a *App) publishHistoryLocation(e *cmdexec.Execution, prepared locatedHistory, outside bool) error {
	v := locateOf(e)
	s, p := v.owner, v.history
	if !v.originGuard.Matches(a.liveLocationOrigin(v)) || !v.historyGuard.Matches(a.liveHistoryGuard(&historySelectionIntent{owner: s, page: p})) {
		return fmt.Errorf("历史目标已失效")
	}
	// Prepare reveal/fold geometry on a detached page before the model swap.
	destination := p
	if outside {
		label := a.short(prepared.commit.OID)
		if strings.HasPrefix(v.reference, "refs/") {
			label = refLabel(v.reference)
		}
		destination = newPage(p.repo, "筛选外 · "+label, "revision")
	}
	detached := *destination
	detached.folds = maps.Clone(destination.folds)
	detached.selected = historySelected{}
	detached.commits, detached.graph = prepared.commits, prepared.layout
	if !revealCommit(&detached, prepared.commit.OID) {
		return fmt.Errorf("定位结果中缺少目标提交")
	}
	// Returning to the same page after navigating away preserves the Git
	// result, but ends the original request's permission to move focus.
	originActive := v.activate && a.current() == s && s.current() == v.origin &&
		a.navigationFocus() == v.focus
	if v.refreshScope && (!originActive || a.workspacePanelOpen() || p.parkedReading() != v.dormant || p.historyJob.Busy) {
		return fmt.Errorf("view_changed")
	}
	if v.refreshScope && p.historyRefsVersion(s) != v.refsVersion {
		return fmt.Errorf("view_changed")
	}
	metadata := prepared.metadata
	if metadata != nil {
		if !v.refreshScope || outside || prepared.keepWindow || !sameReadRepository(p.repo, metadata.Repo) {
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
		after.ObjectIDs = []string{prepared.commit.OID}
		after.DestinationPageID = destination.id
		live := a.typedTaskGuard(e, &cmdexec.Slot{}, 0)
		if metadata != nil {
			// The observed HEAD and reference counts belong to this location.
			// No independent refresh request or separate commit is made.
			old := a.lifecycleValue(s, p, p.repo, "open")
			fresh := a.lifecycleValue(s, p, metadata.Repo, "refreshed")
			old.Operation, fresh.Operation = e.Result.CommandID, e.Result.CommandID
			fresh.References, fresh.Worktrees, fresh.Stashes = len(metadata.Refs), len(metadata.Worktrees), len(metadata.Stashes)
			lifecycleFact.Set(&before, &old)
			lifecycleFact.Set(&after, &fresh)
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
			if !prepared.keepWindow {
				if metadata != nil {
					s.installPageMetadata(destination, *metadata)
				}
				destination.installHistoryRange(prepared.query, prepared.index, destination.historyBaseline(s), destination.draft)
				destination.historyStart = prepared.query.Skip
				destination.commits, destination.canFold = prepared.commits, prepared.canFold
				destination.more = prepared.index != nil && prepared.query.Skip+len(prepared.commits) < prepared.index.Len()
			}
			if v.latest || v.dormant != nil && !outside {
				destination.detailFocus = false
				destination.detailsHidden = false
				destination.comparisonOnly = false
			}
			destination.primaryReady = true
			if v.dormant != nil && !outside {
				destination.dropReading()
			}
			destination.graph = detached.graph
			destination.folds = detached.folds
			destination.primary.clear()
			destination.reopenFile("")
			return a.uiStateToken()
		})
	})
	if err != nil {
		return err
	}
	intent, err := a.resolveHistorySelection(cmdexec.Args{Repository: s.repo.Identity(), Page: destination.id, Mode: "replace", Commits: []string{prepared.commit.OID}, Cursor: prepared.commit.OID})
	if err != nil {
		return err
	}
	// A history.select producer has a different command/root target from
	// blame.open. Its reuse candidate is not an admitted cross-command lease.
	intent.reuse = nil
	e.Attach(intent)
	err = a.locationCommitTask(e, destination, "select-located-commit", func(*cmdexec.Task) error { return a.applyHistorySelection(e, selectionOf(e)) })
	if err == nil {
		destination.revealHistoryRow(intent.row, ui.Center)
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

func (a *App) cancelLocationExecution(e *cmdexec.Execution, code, message string) {
	source := locateOf(e).source
	var destination *page
	if selectionOf(e) != nil {
		destination = selectionOf(e).page
	}
	e.Kernel.Cancel(code, message)
	if source.locationJob.Command != nil && source.locationJob.Command.Execution == e {
		source.locationJob.Stop()
	}
	if destination != nil {
		for _, j := range []*cmdexec.Slot{&destination.detailJob, &destination.fileJob, &destination.treeJob} {
			if j.Command != nil && j.Command.Execution == e {
				j.Stop()
			}
		}
	}
}

func stopLegacyLocation(s *session) {
	if s.locateJob.Command == nil || locateOf(s.locateJob.Command.Execution) == nil {
		s.locateJob.Stop()
	}
}
