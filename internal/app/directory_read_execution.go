package app

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// Directory facts describe applied expansion/metadata, not an in-flight read.
// Counts keep bulk results bounded; Path on the target identifies a single dir.
type directorySummary struct {
	Expanded    bool   `json:"expanded"`
	Loaded      bool   `json:"loaded"`
	LoadedCount int    `json:"loadedCount"`
	FullLoaded  bool   `json:"fullLoaded"`
	Error       string `json:"error,omitempty"`
}

var directoryFact = cmdkernel.NewFact[directorySummary](390, "directory")

func (a *App) directoryIntent(s *session, p *page) *treeDirectoryIntent {
	v := &treeDirectoryIntent{owner: s, page: p, guard: a.historyOwnerGuard(s, p), comparison: p.comparison, mode: p.mode, side: p.side, scope: p.scope, selection: p.selected.revision}
	if p.directory != nil {
		v.key = p.directory.key
	}
	return v
}

func (a *App) resolveDirectoryRead(id string, args cmdexec.Args) (*treeDirectoryIntent, error) {
	check := args
	if id == "tree.retry" {
		check = cmdexec.Args{Tree: "files", Expanded: cmdexec.Bool(false), Repository: args.Repository, Page: args.Page}
	}
	target, err := a.resolveFileDirectoryExpansion(check)
	if err != nil {
		return nil, err
	}
	p := target.page
	if args.ProjectionToken != "" && args.ProjectionToken != fileTreeToken(p) {
		return nil, fmt.Errorf("目录视图已变化，请重新查询")
	}
	v := a.directoryIntent(target.owner, p)
	v.args, v.paths, v.retry, v.changes = args, target.paths, id == "tree.retry", target.changes
	if v.retry {
		if p.mode != 1 || p.directory == nil {
			return nil, fmt.Errorf("请先切换到文件树")
		}
		if args.Target != "" {
			if err := validateReadingPath(args.Target); err != nil {
				return nil, err
			}
			if p.directory.failed[args.Target] != "" {
				v.paths = []string{args.Target}
			}
		} else {
			for dir := range p.directory.failed {
				v.paths = append(v.paths, dir)
			}
			sort.Strings(v.paths)
		}
		if len(v.paths) == 0 {
			return nil, fmt.Errorf("没有需要重试的目录")
		}
		v.read = true
	} else if len(v.changes) > 0 {
		if p.directory != nil && !p.fileOptions.Whole() {
			for _, change := range v.changes {
				if change.expanded {
					for _, dir := range change.paths {
						if _, loaded := p.directory.dirs[dir]; !loaded && p.directory.failed[dir] == "" {
							v.read = true
						}
					}
				}
			}
		}
	} else if p.directory != nil && *args.Expanded && args.Mode != "loaded" {
		v.all = args.Target == ""
		v.read = v.all && !p.directory.fullLoaded
		if !v.all && !p.fileOptions.Whole() {
			for _, dir := range v.paths {
				if _, loaded := p.directory.dirs[dir]; !loaded && p.directory.failed[dir] == "" {
					v.read = true
				}
			}
		}
	}
	if v.read && a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	// A path-view transaction owns its full-tree read. Do not silently attach a
	// lazy read to it or cancel it merely by opening an individual directory.
	if v.read && !v.all && p.treeJob.Busy && p.directoryReadFull {
		return nil, fmt.Errorf("请等待读取完成")
	}
	return v, nil
}

func (a *App) directoryGuard(v *treeDirectoryIntent, generation *uint64) cmdkernel.Guard {
	if v == nil || v.page == nil || v.owner == nil {
		return cmdkernel.Guard{}
	}
	p := v.page
	if p.loadingSnapshot || p.detailJob.Busy || p.detail.next.selected || p.detail.next.mode != nil || v.comparison != p.comparison || v.mode != p.mode || v.side != p.side || v.scope != p.scope || v.selection != p.selected.revision || v.key != "" && (p.directory == nil || p.directory.key != v.key) {
		return cmdkernel.Guard{}
	}
	g := a.liveHistoryGuard(&historySelectionIntent{owner: v.owner, page: p})
	if generation != nil {
		g.Requests = []cmdkernel.RequestFence{{Lane: "tree-job", Generation: *generation}}
	}
	return g
}

func directoryValue(p *page, dir string) *directorySummary {
	v := &directorySummary{Expanded: !p.treeCollapsed, Loaded: p.directory == nil}
	if dir != "" {
		v.Expanded = p.openDirs.Has(dir)
	}
	if p.directory != nil {
		v.FullLoaded, v.LoadedCount = p.directory.fullLoaded, len(p.directory.dirs)
		if dir == "" {
			v.Loaded = p.directory.fullLoaded
		} else {
			_, v.Loaded = p.directory.dirs[dir]
			v.Error = p.directory.failed[dir]
		}
	}
	return v
}

func (a *App) newDirectoryExecution(result cmdexec.Result, v *treeDirectoryIntent) (*cmdexec.Execution, error) {
	var binding *gitread.Binding
	var err error
	if v.read {
		binding, err = a.bindingForTask(a.executionForLocation(v.page.repo.Location()))
		if err != nil {
			return nil, err
		}
	}
	target := cmdkernel.Target{Owner: v.guard.Owner, ObjectIDs: []string{v.comparison.Old, v.comparison.New}, Path: v.args.Target, Facts: cmdkernel.Facts{directoryFact.Of(directoryValue(v.page, v.args.Target))}}
	if !v.retry && v.args.Expanded != nil {
		directoryFact.In(target).Expanded = *v.args.Expanded
	}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: v.guard, Binding: binding, Target: target})
	if err != nil {
		return nil, err
	}
	e := &cmdexec.Execution{Result: result, Kernel: k, Intent: v}
	k.OnTerminal = func() { v.owner = nil; v.page = nil; v.paths = nil; v.changes = nil }
	return e, nil
}

func (a *App) commitDirectory(e *cmdexec.Execution, kind, dir string, after *directorySummary, swap func()) error {
	v, p := directoryOf(e), directoryOf(e).page
	before := e.Kernel.Result.Target.Clone()
	before.Path = dir
	directoryFact.Set(&before, directoryValue(p, dir))
	next := before.Clone()
	directoryFact.Set(&next, after)
	facts := []cmdkernel.Effect{{Kind: kind, Before: before, After: next}}
	apply := func() cmdkernel.StateToken { swap(); return a.uiStateToken() }
	var err error
	if task := a.commands.activeTask; task != nil {
		err = task.Kernel.Commit(a.directoryGuard(v, &p.treeJob.Seq), facts, apply)
	} else {
		err = e.Kernel.Commit(a.directoryGuard(v, nil), facts, apply)
	}
	if err == nil {
		rememberDetail(p)
	}
	return err
}

// Starting a new metadata demand supersedes the previous queued demand. The
// already published expansion/metadata stays applied. The new execution owns
// every serial continuation and retains its admission-time Binding.
func (a *App) applyDirectoryCommand(e *cmdexec.Execution) error {
	v, p := directoryOf(e), directoryOf(e).page
	if !v.guard.Matches(a.directoryGuard(v, nil)) {
		return fmt.Errorf("目录目标已失效")
	}
	args := v.args
	if v.read {
		p.treeJob.Stop()
		p.directoryReadPaused = false
		p.directoryLoading, p.expandAllPending = "", false
	}
	if v.all && v.read {
		p.expandAllPending = true
		a.startDirectoryRead(v, e, "*")
		return nil
	}
	if len(v.changes) > 0 {
		facts := []cmdkernel.Effect{}
		for _, change := range v.changes {
			before := e.Kernel.Result.Target.Clone()
			before.Path = change.target
			directoryFact.Set(&before, directoryValue(p, change.target))
			after := before.Clone()
			directoryFact.In(after).Expanded = change.expanded
			facts = append(facts, cmdkernel.Effect{Kind: "directory.expansion.applied", Before: before, After: after})
		}
		if err := e.Kernel.Commit(a.directoryGuard(v, nil), facts, func() cmdkernel.StateToken {
			for _, change := range v.changes {
				applyFileDirectoryExpansion(p, change.paths, change.expanded)
			}
			return a.uiStateToken()
		}); err != nil {
			return err
		}
		rememberDetail(p)
		if v.read {
			a.continueDirectoryRead(v, e)
		} else if p.treeJob.Busy && !p.directoryReadFull && !directoryExpanded(p, p.directoryLoading) {
			p.treeJob.Stop()
			p.directoryLoading = ""
		}
		return nil
	}
	model := p.directory
	if v.all && model != nil {
		model = model.copy()
		indexFullDirectories(model)
	}
	after := directoryValue(p, args.Target)
	kind := "directory.expansion.applied"
	if v.retry {
		kind = "directory.retry.requested"
		// Failed entries remain retryable until their own successful read.
		// Canceling the first queued read must not erase later failures.
	} else {
		after.Expanded = *args.Expanded
	}
	if model != nil {
		after.LoadedCount, after.FullLoaded = len(model.dirs), model.fullLoaded
	}
	err := a.commitDirectory(e, kind, args.Target, after, func() {
		if model != nil && model != p.directory {
			p.publishDirectory(model)
		}
		if v.retry {
			p.treeJob.Err = ""
		} else if args.Target != "" {
			applyFileDirectoryExpansion(p, v.paths, *args.Expanded)
		} else if !*args.Expanded {
			collapseFileTree(p)
		} else {
			expandLoadedFileTree(p)
		}
	})
	if err != nil {
		return err
	}
	if v.read {
		a.continueDirectoryRead(v, e)
	} else if p.treeJob.Busy && !p.directoryReadFull && !directoryExpanded(p, p.directoryLoading) {
		p.treeJob.Stop()
		p.directoryLoading = ""
	}
	return nil
}

func applyFileDirectoryExpansion(p *page, paths []string, expanded bool) {
	p.captureFilesComponentPose()
	p.filesReadingVersion++
	p.filesRevealSerial++
	var base ui.Selection[string]
	for _, dir := range p.filterTreeOpen {
		base.Add(dir)
	}
	for _, dir := range paths {
		if expanded {
			p.openDirs.Add(dir)
			base.Add(dir)
		} else {
			p.openDirs.Remove(dir)
			base.Remove(dir)
		}
	}
	if expanded {
		p.treeCollapsed = false
	}
	if p.filterTreeActive {
		p.filterTreeOpen = slices.Collect(base.All())
	}
	if detailMatchesSnapshot(p) {
		rememberDetail(p)
	}
}

func pendingDirectory(p *page) string {
	var pending []string
	for dir := range p.openDirs.All() {
		if !directoryExpanded(p, dir) || p.directory.failed[dir] != "" {
			continue
		}
		if _, loaded := p.directory.dirs[dir]; loaded {
			continue
		}
		if _, folder := p.children[dir]; folder {
			pending = append(pending, dir)
		}
	}
	sort.Strings(pending)
	if len(pending) > 0 {
		return pending[0]
	}
	return ""
}

func (a *App) continueDirectoryRead(v *treeDirectoryIntent, e *cmdexec.Execution) {
	if !v.guard.Matches(a.directoryGuard(v, nil)) {
		return
	}
	dir := ""
	if v.retry {
		if len(v.paths) > 0 {
			dir, v.paths = v.paths[0], v.paths[1:]
		}
	} else if !v.page.fileOptions.Whole() {
		dir = pendingDirectory(v.page)
	}
	if dir != "" {
		a.startDirectoryRead(v, e, dir)
	}
}

func (a *App) startDirectoryRead(v *treeDirectoryIntent, e *cmdexec.Execution, dir string) {
	if e == nil || directoryOf(e) != v || e.Kernel == nil {
		a.error = "目录读取缺少原执行合同"
		return
	}
	p, r, rev := v.page, v.page.repo, v.comparison.New
	p.directoryLoading = dir
	full := v.all
	p.directoryReadFull = full
	kind := "load-directory"
	if full {
		kind = "load-tree"
	}
	a.withLocationBinding(e, func() {
		a.taskRepo(&p.treeJob, r, kind, func(ctx context.Context) (func(), error) {
			var entries []gitread.File
			var err error
			if full {
				entries, err = r.Tree(ctx, rev)
			} else {
				entries, err = r.TreeDirectory(ctx, rev, dir)
			}
			return func() {
				if !v.guard.Matches(a.directoryGuard(v, nil)) {
					return
				}
				next := p.directory.copy()
				if err != nil {
					if !full {
						next.failed[dir] = err.Error()
						after := directoryValue(p, dir)
						after.Error = err.Error()
						if failure := a.commitDirectory(e, "directory.metadata.failed", dir, after, func() { p.publishDirectory(next) }); failure != nil {
							e.Fail("publication_failed", failure.Error())
							return
						}
					}
				} else {
					if full {
						next.full, next.fullLoaded = entries, true
						indexFullDirectories(next)
						next.failed = map[string]string{}
					} else {
						next.dirs[dir] = entries
						delete(next.failed, dir)
					}
					factDir := dir
					if full {
						factDir = ""
					}
					after := directoryValue(p, factDir)
					after.Loaded, after.FullLoaded, after.LoadedCount, after.Error = true, next.fullLoaded, len(next.dirs), ""
					if full {
						after.Expanded = true
					}
					publish := func() {
						p.publishDirectory(next)
						if full {
							expandLoadedFileTree(p)
						}
					}
					if failure := a.commitDirectory(e, "directory.metadata.loaded", factDir, after, publish); failure != nil {
						e.Fail("publication_failed", failure.Error())
						return
					}
				}
				if !full {
					a.continueDirectoryRead(v, e)
				}
			}, err
		})
	})

	seq := p.treeJob.Seq
	p.treeJob.OnResult = func(error) {
		if p.treeJob.Seq == seq {
			p.directoryLoading, p.expandAllPending = "", false
			p.directoryReadFull = false
		}
	}
}

type UIDirectoryRead struct {
	RequestID string `json:"requestId,omitempty"`
	Path      string `json:"path"`
	Kind      string `json:"kind"`
}

func directoryReadState(p *page) *UIDirectoryRead {
	if !p.treeJob.Busy || p.directoryLoading == "" {
		return nil
	}
	v := &UIDirectoryRead{Path: p.directoryLoading, Kind: "rebuild"}
	if c := p.treeJob.Command; c != nil {
		if directoryOf(c.Execution) == nil {
			return nil // filesView.pending describes the other full-tree owner.
		}
		v.RequestID, v.Kind = c.Execution.Result.RequestID, c.Kind
	}
	return v
}
