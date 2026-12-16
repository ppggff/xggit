package app

import (
	"context"
	"fmt"

	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
)

type filesViewIntent struct {
	sort                     string
	foldersFirst             bool
	owner                    *session
	page                     *page
	guard                    commandKernelGuard
	comparison               gitread.Comparison
	mode, side               int
	scope                    string
	selection                uint64
	whole, flat, read, clear bool
	query                    *string
	version                  uint64
}

func fileTreeValue(p *page) commandKernelFileTree {
	v := commandKernelFileTree{Sort: fileSortID(p.fileSort), FoldersFirst: p.filesFoldersFirst, Filter: p.fileFilter, Scope: "changes", Layout: "tree"}
	if p.mode == 1 {
		v.Scope = "loaded"
		if p.wholeTree {
			v.Scope = "all"
		}
	}
	if p.flatFiles {
		v.Layout = "list"
	}
	return v
}

func (v *filesViewIntent) matches(p *page) bool {
	return p.pendingDetailMode == nil && !p.selectionPending && !p.detailJob.busy && v.comparison == p.comparison && v.mode == p.mode && v.side == p.side && v.scope == p.scope && v.selection == p.selected.revision
}

func (a *App) resolveFilesView(id string, args uiCommandArgs) (*filesViewIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	s, p, err := a.commandOwnerPage(args, readingPage)
	if err != nil {
		return nil, err
	}
	if s.unavailable != nil {
		return nil, fmt.Errorf("仓库暂不可用，请重试")
	}
	if p.loadingSnapshot || p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil || p.pendingDetailMode != nil || p.detailJob.busy || p.selectionPending {
		return nil, fmt.Errorf("请等待读取完成")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != fileTreeToken(p) {
		return nil, fmt.Errorf("目录视图已变化，请重新查询")
	}
	v := &filesViewIntent{owner: s, page: p, guard: a.historyOwnerGuard(s, p), comparison: p.comparison, mode: p.mode, side: p.side, scope: p.scope, selection: p.selected.revision, whole: p.wholeTree, flat: p.flatFiles}
	switch id {
	case "files.filter":
		if args.Query == nil {
			args.Query = uiText("")
		}
		v.query = args.Query
		v.clear = *args.Query == ""
		if v.clear && p.directory != nil {
			v.whole = p.flatFiles
		}
	case "files.scope":
		v.query = args.Query
		if p.directory == nil || p.mode != 1 {
			return nil, fmt.Errorf("请先切换到文件树")
		}
		v.whole = args.Scope == "all"
		if !v.whole {
			v.flat = false
		}
	case "files.sort":
		if args.Sort == "" && args.FoldersFirst == nil {
			return nil, fmt.Errorf("请指定排序方式或文件夹优先")
		}
		v.sort, v.foldersFirst = fileSortID(p.fileSort), p.filesFoldersFirst
		if args.Sort != "" {
			v.sort = args.Sort
		}
		if args.FoldersFirst != nil {
			v.foldersFirst = *args.FoldersFirst
		}
		return v, nil
	case "files.layout":
		if p.mode == 1 && p.directory == nil {
			return nil, fmt.Errorf("请先加载文件树")
		}
		v.flat = args.Mode == "list"
		if v.flat && p.directory != nil {
			v.whole = true
		}
	}
	v.read = id != "files.filter" && p.directory != nil && v.whole && !p.directory.fullLoaded
	if v.read && a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	return v, nil
}

func (a *App) filesViewGuard(v *filesViewIntent, generation *uint64) commandKernelGuard {
	if v.page == nil || !v.matches(v.page) {
		return commandKernelGuard{}
	}
	if generation != nil && v.page.filesViewVersion != v.version {
		return commandKernelGuard{}
	}
	g := a.liveHistoryGuard(&historySelectionIntent{owner: v.owner, page: v.page})
	if generation != nil {
		g.Requests = []commandKernelRequestFence{{Lane: "files-view", Generation: v.page.filesViewVersion}, {Lane: "tree-job", Generation: *generation}}
	}
	return g
}

func (a *App) newFilesViewExecution(result UICommandResult, v *filesViewIntent) (*uiCommandExecution, error) {
	var binding *gitread.Binding
	var err error
	if v.read {
		binding, err = a.bindingForTask(a.executionForLocation(v.page.repo.Location()))
		if err != nil {
			return nil, err
		}
	}
	desired := fileTreeValue(v.page)
	if v.sort != "" {
		desired.Sort, desired.FoldersFirst = v.sort, v.foldersFirst
	}
	if v.query != nil {
		desired.Filter = *v.query
	}
	if v.mode == 1 {
		desired.Scope = "loaded"
		if v.whole {
			desired.Scope = "all"
		}
	}
	if v.flat {
		desired.Layout = "list"
	} else {
		desired.Layout = "tree"
	}
	target := commandKernelTarget{Owner: v.guard.Owner, ObjectIDs: []string{v.comparison.Old, v.comparison.New}, FileTree: &desired}
	k, err := startCommandKernel(context.Background(), commandKernelStart{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: v.guard, Binding: binding, Target: target})
	if err != nil {
		return nil, err
	}
	e := &uiCommandExecution{result: result, kernel: k, files: v}
	k.onTerminal = func() { v.owner = nil; v.page = nil }
	return e, nil
}

func (a *App) commitFilesView(e *uiCommandExecution, kind string, model *directoryTree, filterOnly bool) error {
	v, p := e.files, e.files.page
	before := e.kernel.result.Target.clone()
	state := fileTreeValue(p)
	before.FileTree = &state
	after := before.clone()
	if v.sort != "" {
		after.FileTree.Sort, after.FileTree.FoldersFirst = v.sort, v.foldersFirst
	}
	if v.query != nil {
		after.FileTree.Filter = *v.query
	}
	if !filterOnly {
		if p.mode == 1 {
			after.FileTree.Scope = "loaded"
			if v.whole {
				after.FileTree.Scope = "all"
			}
		}
		after.FileTree.Layout = "tree"
		if v.flat {
			after.FileTree.Layout = "list"
		}
	}
	swap := func() UIStateToken {
		if v.sort != "" {
			if fileSortID(p.fileSort) == v.sort && p.filesFoldersFirst == v.foldersFirst {
				return a.uiStateToken()
			}
			p.fileSort, p.filesFoldersFirst = v.sort, v.foldersFirst
			if p.fileSort == "default" {
				p.fileSort = ""
			}
			p.rebuildFileTree(false)
			p.restoreFilesPosition(stdwidgets.ListPosition{}, "")
			return a.uiStateToken()
		}
		if v.query != nil {
			p.fileFilter = *v.query
		}
		if !filterOnly {
			p.wholeTree, p.flatFiles = v.whole, v.flat
		}
		if model != nil {
			p.publishDirectory(model)
		} else if !filterOnly && p.directory != nil {
			p.publishDirectory(p.directory)
		} else {
			p.buildTree()
		}
		return a.uiStateToken()
	}
	facts := []commandKernelEffect{{Kind: kind, Before: before, After: after}}
	var err error
	if task := a.commands.activeTask; task != nil {
		err = task.kernel.commit(a.filesViewGuard(v, &p.treeJob.seq), facts, swap)
	} else {
		err = e.kernel.commit(a.filesViewGuard(v, nil), facts, swap)
	}
	if err == nil {
		rememberDetail(p)
	}
	return err
}

func (a *App) applyFilesView(e *uiCommandExecution) error {
	v, p := e.files, e.files.page
	if !v.guard.matches(a.filesViewGuard(v, nil)) {
		return fmt.Errorf("历史目标已失效")
	}
	a.cancelKeyboardTransfer()
	if e.result.CommandID == "files.sort" {
		return a.commitFilesView(e, "files.view.applied", nil, false)
	}
	if e.result.CommandID == "files.filter" {
		if v.clear {
			if p.treeJob.busy {
				p.directoryReadPaused = true
			}
			p.treeJob.stop()
			p.filesViewVersion++
			p.directoryLoading = ""
			p.expandAllPending = false
		}
		return a.commitFilesView(e, "files.filter.applied", nil, !v.clear)
	}
	// A submitted draft is an actual synchronous prefix of this scope command.
	// Later typing must not be replaced by the asynchronous full-tree result.
	if v.query != nil && v.read {
		if err := a.commitFilesView(e, "files.filter.applied", nil, true); err != nil {
			return err
		}
		v.query = nil
	}
	p.treeJob.stop()
	p.directoryReadPaused = false
	p.filesViewVersion++
	v.version = p.filesViewVersion
	p.directoryLoading = ""
	p.expandAllPending = false
	if !v.read {
		return a.commitFilesView(e, "files.view.applied", nil, false)
	}
	r, rev, key := p.repo, v.comparison.New, p.directory.key
	p.directoryLoading = "*"
	p.directoryReadFull = true
	a.withLocationBinding(e, func() {
		a.taskRepo(&p.treeJob, r, "configure-files", func(ctx context.Context) (func(), error) {
			files, err := r.Tree(ctx, rev)
			if err != nil {
				return nil, err
			}
			return func() {
				if p.directory == nil || p.directory.key != key {
					return
				}
				next := p.directory.copy()
				next.full, next.fullLoaded = files, true
				if err := a.commitFilesView(e, "files.view.applied", next, false); err != nil {
					e.fail("publication_failed", err.Error())
				}
			}, nil
		})
	})
	seq := p.treeJob.seq
	p.treeJob.onResult = func(error) {
		if p.treeJob.seq == seq {
			p.directoryLoading = ""
			p.directoryReadFull = false
		}
	}
	return nil
}

type UIFilesViewState struct {
	Sort              string              `json:"sort"`
	FoldersFirst      bool                `json:"foldersFirst"`
	PartialList       bool                `json:"partialList,omitempty"`
	StatisticsLoading bool                `json:"statisticsLoading,omitempty"`
	StatisticsError   string              `json:"statisticsError,omitempty"`
	Filter            string              `json:"filter"`
	Scope             string              `json:"scope"`
	Layout            string              `json:"layout"`
	Pending           *UIFilesViewPending `json:"pending,omitempty"`
}
type UIFilesViewPending struct {
	RequestID string `json:"requestId"`
	Scope     string `json:"scope"`
	Layout    string `json:"layout"`
}

func (a *App) filesViewState(p *page) *UIFilesViewState {
	if !readingPage(p) {
		return nil
	}
	v := fileTreeValue(p)
	out := &UIFilesViewState{Sort: v.Sort, FoldersFirst: v.FoldersFirst, PartialList: p.fileListPartial, StatisticsLoading: p.statsJob.busy, Filter: v.Filter, Scope: v.Scope, Layout: v.Layout}
	if p.mode == 1 && p.directory != nil && p.directory.comparison == p.comparison {
		out.StatisticsError = p.directory.statisticsError
	} else if p.directory == nil && (p.mode == 1 || len(p.files) > 0) {
		out.StatisticsError = p.fileStatisticsError
	}
	if p.treeJob.busy {
		for i := len(a.commands.order) - 1; i >= 0; i-- {
			e := a.commands.executions[a.commands.order[i]]
			if e == nil || e.files == nil || e.files.page != p || !e.files.read || !e.kernel.running() || !e.files.matches(p) {
				continue
			}
			t := e.kernel.result.Target.FileTree
			out.Pending = &UIFilesViewPending{RequestID: e.result.RequestID, Scope: t.Scope, Layout: t.Layout}
			break
		}
	}
	return out
}
