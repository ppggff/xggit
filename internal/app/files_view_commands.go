package app

import (
	"context"
	"fmt"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
)

var fileTreeFact = cmdkernel.NewFact[filelist.Summary](400, "fileTree")

// filesTarget is the part every files.* request shares.
type filesTarget struct {
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}
type filesFilterRequest struct {
	filesTarget
	Query *string `json:"query,omitempty"`
}
type filesScopeRequest struct {
	Scope string `json:"scope,omitempty"`
	filesTarget
	Query *string `json:"query,omitempty"`
}
type filesSortRequest struct {
	Sort         string `json:"sort,omitempty"`
	FoldersFirst *bool  `json:"foldersFirst,omitempty"`
	filesTarget
}
type filesLayoutRequest struct {
	Mode string `json:"mode,omitempty"`
	filesTarget
}

// filesParameters adds the target shared by files.* after a command's own values.
func filesParameters(own ...feature.Parameter) []feature.Parameter {
	return append(own,
		feature.Parameter{Name: "repository", Title: "仓库 ID", Type: "string"},
		feature.Parameter{Name: "page", Title: "页面 ID", Type: "string"},
		feature.Parameter{Name: "projectionToken", Title: "目录视图版本", Type: "string"})
}
func filesFilterDefinition() commandDefinition {
	return commandDefinition{handler: handleFilesFilter, contract: contract(availableFiles, stateFileReading, feature.ResultReading), admission: feature.AdmitResolved, undo: undoNone, repository: true, page: true, action: "filter-files",
		UICommandSpec: UICommandSpec{ID: "files.filter", Title: "过滤文件路径", Parameters: filesParameters(
			feature.Parameter{Name: "query", Title: "文件路径过滤", Type: "string"})}}
}
func filesScopeDefinition() commandDefinition {
	return commandDefinition{handler: handleFilesScope, contract: contract(availableFiles, stateFileReading, feature.ResultReading), admission: feature.AdmitResolved, undo: undoNone, repository: true, page: true, async: true, action: "search-files",
		UICommandSpec: UICommandSpec{ID: "files.scope", Title: "切换文件路径范围", Parameters: filesParameters(
			feature.Parameter{Name: "scope", Title: "文件路径范围", Type: "string", Required: true, Enum: []string{"loaded", "all"}},
			feature.Parameter{Name: "query", Title: "文件路径过滤", Type: "string"})}}
}
func filesSortDefinition() commandDefinition {
	return commandDefinition{handler: handleFilesSort, contract: contract(availableFiles, stateFileReading, feature.ResultReading), admission: feature.AdmitResolved, undo: undoNone, repository: true, page: true, action: "layout",
		UICommandSpec: UICommandSpec{ID: "files.sort", Title: "设置文件排序", Parameters: filesParameters(
			feature.Parameter{Name: "sort", Title: "排序方式", Type: "string", Enum: []string{filelist.SortDefault, filelist.SortName, filelist.SortNameDescending}},
			feature.Parameter{Name: "foldersFirst", Title: "文件夹优先", Type: "boolean"})}}
}
func filesLayoutDefinition() commandDefinition {
	return commandDefinition{handler: handleFilesLayout, contract: contract(availableFiles, stateFileReading, feature.ResultReading), admission: feature.AdmitResolved, undo: undoNone, repository: true, page: true, async: true, action: "layout",
		UICommandSpec: UICommandSpec{ID: "files.layout", Title: "切换文件列表形态", Parameters: filesParameters(
			feature.Parameter{Name: "mode", Title: "文件列表形态", Type: "string", Required: true, Enum: []string{"tree", "list"}})}}
}

// filesFormDefaults fills a command form from the page, which may be absent.
func filesFormDefaults(id string, p *page) map[string]string {
	var options filelist.Options
	if p != nil {
		options = p.fileOptions
	}
	switch id {
	case "files.scope":
		return map[string]string{"query": options.Filter(), "scope": "all"}
	case "files.layout":
		return map[string]string{"mode": options.Summary(false).Layout}
	}
	if p == nil {
		return nil
	}
	if id == "files.filter" {
		return map[string]string{"query": options.Filter()}
	}
	order := options.Order()
	return map[string]string{"sort": order.Sort, "foldersFirst": strconv.FormatBool(order.FoldersFirst)}
}

type filesViewIntent struct {
	owner      *session
	page       *page
	guard      cmdkernel.Guard
	comparison gitread.Comparison
	mode, side int
	scope      string
	selection  uint64
	change     filelist.Change
	read       bool
	version    uint64
}

func filesViewOf(e *cmdexec.Execution) *filesViewIntent { return cmdexec.ValueOf[filesViewIntent](e) }

func (v *filesViewIntent) taskGuard(a *App, generation uint64) cmdkernel.Guard {
	return a.filesViewGuard(v, &generation)
}

func fileTreeValue(p *page) filelist.Summary { return p.fileOptions.Summary(p.mode == 1) }

func (v *filesViewIntent) matches(p *page) bool {
	return p.detail.next.mode == nil && !p.detail.next.selected && !p.detailJob.Busy && v.comparison == p.Comparison && v.mode == p.mode && v.side == p.Side && v.scope == p.Scope && v.selection == p.selected.Revision()
}

func (a *App) prepareFilesView(target filesTarget) (*filesViewIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	s, p, err := a.commandOwnerPage(cmdexec.Args{Repository: target.Repository, Page: target.Page}, readingPage)
	if err != nil {
		return nil, err
	}
	if s.unavailable != nil {
		return nil, fmt.Errorf("仓库暂不可用，请重试")
	}
	if p.loadingSnapshot || p.restoreUnfinished() || p.detail.next.mode != nil || p.detailJob.Busy || p.detail.next.selected {
		return nil, fmt.Errorf("请等待读取完成")
	}
	if target.ProjectionToken != "" && target.ProjectionToken != fileTreeToken(p) {
		return nil, fmt.Errorf("目录视图已变化，请重新查询")
	}
	return &filesViewIntent{owner: s, page: p, guard: a.historyOwnerGuard(s, p), comparison: p.Comparison, mode: p.mode, side: p.Side, scope: p.Scope, selection: p.selected.Revision()}, nil
}

func (a *App) resolveFilesFilter(_ string, r filesFilterRequest) (*filesViewIntent, error) {
	v, err := a.prepareFilesView(r.filesTarget)
	if err != nil {
		return nil, err
	}
	query := ""
	if r.Query != nil {
		query = *r.Query
	}
	v.change = v.page.fileOptions.FilterChange(query, v.page.directory != nil)
	return v, nil
}

func (a *App) resolveFilesSort(_ string, r filesSortRequest) (*filesViewIntent, error) {
	v, err := a.prepareFilesView(r.filesTarget)
	if err != nil {
		return nil, err
	}
	if r.Sort == "" && r.FoldersFirst == nil {
		return nil, fmt.Errorf("请指定排序方式或文件夹优先")
	}
	order := v.page.fileOptions.Order()
	if r.Sort != "" {
		order.Sort = r.Sort
	}
	if r.FoldersFirst != nil {
		order.FoldersFirst = *r.FoldersFirst
	}
	v.change = filelist.OrderChange(order)
	return v, nil
}

func (a *App) resolveFilesScope(_ string, r filesScopeRequest) (*filesViewIntent, error) {
	v, err := a.prepareFilesView(r.filesTarget)
	if err != nil {
		return nil, err
	}
	if v.page.directory == nil || v.page.mode != 1 {
		return nil, fmt.Errorf("请先切换到文件树")
	}
	change := filelist.ScopeChange(r.Scope == "all")
	if r.Query != nil {
		change = change.WithFilter(*r.Query)
	}
	return a.prepareFilesRead(v, change)
}

func (a *App) resolveFilesLayout(_ string, r filesLayoutRequest) (*filesViewIntent, error) {
	v, err := a.prepareFilesView(r.filesTarget)
	if err != nil {
		return nil, err
	}
	if v.page.mode == 1 && v.page.directory == nil {
		return nil, fmt.Errorf("请先加载文件树")
	}
	return a.prepareFilesRead(v, filelist.LayoutChange(r.Mode == "list", v.page.directory != nil))
}

// prepareFilesRead decides whether the change must first read every path.
func (a *App) prepareFilesRead(v *filesViewIntent, change filelist.Change) (*filesViewIntent, error) {
	p := v.page
	v.change = change
	v.read = p.directory != nil && change.Apply(p.fileOptions).Whole() && !p.directory.fullLoaded
	if v.read && a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	return v, nil
}

func (a *App) filesViewGuard(v *filesViewIntent, generation *uint64) cmdkernel.Guard {
	if v.page == nil || !v.matches(v.page) {
		return cmdkernel.Guard{}
	}
	if generation != nil && v.page.filesViewVersion != v.version {
		return cmdkernel.Guard{}
	}
	g := a.liveHistoryGuard(&historySelectionIntent{owner: v.owner, page: v.page})
	if generation != nil {
		g.Requests = []cmdkernel.RequestFence{{Lane: "files-view", Generation: v.page.filesViewVersion}, {Lane: "tree-job", Generation: *generation}}
	}
	return g
}

func (a *App) newFilesViewExecution(result cmdexec.Result, v *filesViewIntent) (*cmdexec.Execution, error) {
	var binding *gitread.Binding
	var err error
	if v.read {
		binding, err = a.bindingForTask(a.executionForLocation(v.page.repo.Location()))
		if err != nil {
			return nil, err
		}
	}
	desired := v.change.Apply(v.page.fileOptions).Summary(v.mode == 1)
	target := cmdkernel.Target{Owner: v.guard.Owner, ObjectIDs: []string{v.comparison.Old, v.comparison.New}, Facts: cmdkernel.Facts{fileTreeFact.Of(&desired)}}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: v.guard, Binding: binding, Target: target})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() { v.owner = nil; v.page = nil }
	return e, nil
}

// commitFilesView replaces the page's options and then lists the files again.
func (a *App) commitFilesView(e *cmdexec.Execution, v *filesViewIntent, kind string, change filelist.Change, relist func()) error {
	p := v.page
	current := p.fileOptions
	next := change.Apply(current)
	before, after := e.Kernel.Result.Target.Clone(), e.Kernel.Result.Target.Clone()
	from, to := current.Summary(p.mode == 1), next.Summary(p.mode == 1)
	fileTreeFact.Set(&before, &from)
	fileTreeFact.Set(&after, &to)
	swap := func() cmdkernel.StateToken {
		p.fileOptions = next
		relist()
		return a.uiStateToken()
	}
	facts := []cmdkernel.Effect{{Kind: kind, Before: before, After: after}}
	var err error
	if task := a.commands.activeTask; task != nil {
		err = task.Kernel.Commit(a.filesViewGuard(v, &p.treeJob.Seq), facts, swap)
	} else {
		err = e.Kernel.Commit(a.filesViewGuard(v, nil), facts, swap)
	}
	if err == nil {
		rememberDetail(p)
	}
	return err
}

func (p *page) relistFiles() {
	if p.directory != nil {
		p.publishDirectory(p.directory)
	} else {
		p.buildTree()
	}
}

func (a *App) applyFilesView(e *cmdexec.Execution) error {
	v := filesViewOf(e)
	p := v.page
	if !v.guard.Matches(a.filesViewGuard(v, nil)) {
		return fmt.Errorf("历史目标已失效")
	}
	a.cancelKeyboardTransfer()
	if e.Result.CommandID == "files.sort" {
		before := p.fileOptions
		return a.commitFilesView(e, v, "files.view.applied", v.change, func() {
			if p.fileOptions != before {
				p.rebuildFileTree(false)
				p.restoreFilesPosition(stdwidgets.ListPosition{}, "")
			}
		})
	}
	if e.Result.CommandID == "files.filter" {
		if v.change.Apply(p.fileOptions).Filter() == "" {
			if p.treeJob.Busy {
				p.directoryReadPaused = true
			}
			p.treeJob.Stop()
			p.filesViewVersion++
			p.directoryLoading = ""
			p.expandAllPending = false
		}
		relist := p.buildTree
		if v.change.Relists() {
			relist = p.relistFiles
		}
		return a.commitFilesView(e, v, "files.filter.applied", v.change, relist)
	}
	// A submitted draft is an actual synchronous prefix of this scope command.
	// Later typing must not be replaced by the asynchronous full-tree result.
	if filter, rest, ok := v.change.SplitFilter(); ok && v.read {
		if err := a.commitFilesView(e, v, "files.filter.applied", filter, p.buildTree); err != nil {
			return err
		}
		v.change = rest
	}
	p.treeJob.Stop()
	p.directoryReadPaused = false
	p.filesViewVersion++
	v.version = p.filesViewVersion
	p.directoryLoading = ""
	p.expandAllPending = false
	if !v.read {
		return a.commitFilesView(e, v, "files.view.applied", v.change, p.relistFiles)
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
				if err := a.commitFilesView(e, v, "files.view.applied", v.change, func() { p.publishDirectory(next) }); err != nil {
					e.Fail("publication_failed", err.Error())
				}
			}, nil
		})
	})
	seq := p.treeJob.Seq
	p.treeJob.OnResult = func(error) {
		if p.treeJob.Seq == seq {
			p.directoryLoading = ""
			p.directoryReadFull = false
		}
	}
	return nil
}

type UIFilesViewState struct {
	filelist.Order
	PartialList       bool   `json:"partialList,omitempty"`
	StatisticsLoading bool   `json:"statisticsLoading,omitempty"`
	StatisticsError   string `json:"statisticsError,omitempty"`
	filelist.View
	Pending *UIFilesViewPending `json:"pending,omitempty"`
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
	out := &UIFilesViewState{Order: v.Order, View: v.View, PartialList: p.fileListPartial, StatisticsLoading: p.statsJob.Busy}
	if p.mode == 1 && p.directory != nil && p.directory.comparison == p.Comparison {
		out.StatisticsError = p.directory.statisticsError
	} else if p.directory == nil && (p.mode == 1 || len(p.files) > 0) {
		out.StatisticsError = p.fileStatisticsError
	}
	if p.treeJob.Busy {
		for i := len(a.commands.order) - 1; i >= 0; i-- {
			e := a.commands.executions[a.commands.order[i]]
			if e == nil || !e.Kernel.Running() {
				continue
			}
			if v := filesViewOf(e); v == nil || v.page != p || !v.read || !v.matches(p) {
				continue
			}
			t := fileTreeFact.In(e.Kernel.Result.Target)
			out.Pending = &UIFilesViewPending{RequestID: e.Result.RequestID, Scope: t.Scope, Layout: t.Layout}
			break
		}
	}
	return out
}
