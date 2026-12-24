package app

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/detailread"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

// The requested path never replaces the displayed identity until its payload
// is ready. Retain only immutable context in the bounded completed-result cache.
type fileSelectionIntent struct {
	readtarget.ReadingTarget
	readingSelectionFence
	repo            *gitread.Repo
	documentVersion uint64
	owner           *session
	page            *page
	mode            int
	full            bool
	expansion       uint64
	path            string
	ready           bool
}

func fileOf(e *cmdexec.Execution) *fileSelectionIntent {
	return cmdexec.ValueOf[fileSelectionIntent](e)
}

func (a *App) commandOwnerPageByID(args cmdexec.Args, accepts func(*page) bool) (*session, *page, error) {
	if args.Page == "" {
		return nil, nil, fmt.Errorf("请明确指定页面 ID")
	}
	var owner *session
	var target *page
	for _, s := range a.sessions.All() {
		for _, p := range s.pages.All() {
			if p == nil || p.id != args.Page {
				continue
			}
			if target != nil {
				return nil, nil, fmt.Errorf("页面目标不唯一")
			}
			owner, target = s, p
		}
	}
	if target == nil || !accepts(target) {
		return nil, nil, fmt.Errorf("目标页面已关闭或不支持此阅读操作")
	}
	context := *owner
	context.repo = target.repo
	if args.Repository != "" && !a.catalogSessionMatches(&context, args.Repository) {
		return nil, nil, fmt.Errorf("页面与指定仓库来源不匹配")
	}
	return owner, target, nil
}

func (a *App) commandOwnerPage(args cmdexec.Args, accepts func(*page) bool) (*session, *page, error) {
	if args.Page != "" {
		return a.commandOwnerPageByID(args, accepts)
	}
	// Repository-scoped navigation and preference commands can resolve their
	// repository context here. Formal page commands reject missing PageID before
	// reaching this resolver; they never take this convenience path.
	owner, err := a.commandOwner(args.Repository)
	if err != nil {
		return nil, nil, err
	}
	if owner != nil && owner.current() != nil && accepts(owner.current()) {
		return owner, owner.current(), nil
	}
	return nil, nil, fmt.Errorf("当前页面不支持此阅读操作")
}

// commandOwner is the open repository with this identity, or the one in front.
// It is nil when there is none.
func (a *App) commandOwner(repository string) (*session, error) {
	if repository == "" {
		return a.current(), nil
	}
	var owner *session
	for _, s := range a.sessions.All() {
		if !a.catalogSessionMatches(s, repository) {
			continue
		}
		if owner != nil {
			return nil, fmt.Errorf("仓库目标不唯一，请指定页面")
		}
		owner = s
	}
	return owner, nil
}

func (a *App) resolveFileSelection(args cmdexec.Args) (*fileSelectionIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	s, p, err := a.commandOwnerPageByID(args, readingPage)
	if err != nil {
		return nil, err
	}
	if s.unavailable != nil {
		return nil, fmt.Errorf("仓库暂不可用，请重试")
	}
	if reason := readingPageDisabled(p, "file.select"); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if err := validateReadingFile(p, args.Path); err != nil {
		return nil, err
	}
	if args.Path != p.currentPath || p.fileJob.Busy || p.fileJob.Err != "" || p.fileJob.Result == "input_blocked" {
		if err := a.handoffCollaborationInput(s, p); err != nil {
			return nil, err
		}
	}
	return &fileSelectionIntent{
		ReadingTarget: p.ReadingTarget, readingSelectionFence: a.captureReadingSelection(s, p),
		repo: p.repo, documentVersion: p.bodyDocumentVersion, owner: s, page: p,
		mode: p.mode, full: p.fullContext, expansion: p.openDirs.revision, path: args.Path,
		ready: args.Path == p.currentPath && !p.fileJob.Busy && p.fileJob.Err == "" && p.fileJob.Result != "input_blocked",
	}, nil
}

func (v *fileSelectionIntent) matches(p *page) bool {
	return p.ReadingTarget == v.ReadingTarget && p.mode == v.mode && p.fullContext == v.full && v.matchesSelection(p)
}

// Source identity belongs to the captured endpoint and worktree. A fresh
// metadata descriptor for that source can still receive an earlier result.
func sameReadRepository(current, original *gitread.Repo) bool {
	return current != nil && original != nil && current.Identity() == original.Identity() && current.Location() == original.Location()
}

// Working comparisons may resolve a side through HEAD. A comparison of
// captured object IDs remains valid when an unrelated branch advances.
func sameReadComparison(current, original *gitread.Repo, comparison gitread.Comparison, scope string) bool {
	if !sameReadRepository(current, original) {
		return false
	}
	return current.Head == original.Head || scope == "" && comparison.Scope == "" &&
		fixedFileRevision(comparison.New) && (comparison.Old == "" || fixedFileRevision(comparison.Old))
}

func (a *App) fileSelectionGuard(v *fileSelectionIntent, generation *uint64) cmdkernel.Guard {
	if v.page == nil || !sameReadComparison(v.page.repo, v.repo, v.Comparison, v.Scope) || v.page.bodyDocumentVersion != v.documentVersion || !v.matches(v.page) {
		return cmdkernel.Guard{}
	}
	g := a.liveOpenPageGuard(v.owner, v.page)
	if generation != nil {
		g.Requests = []cmdkernel.RequestFence{{Lane: "file", Generation: *generation}}
	}
	return g
}

func (a *App) newFileSelectionExecution(result cmdexec.Result, v *fileSelectionIntent) (*cmdexec.Execution, error) {
	var binding *gitread.Binding
	var err error
	if !v.ready {
		binding, err = a.bindingForTask(a.executionForLocation(v.page.repo.Location()))
		if err != nil {
			return nil, err
		}
	}
	target := cmdkernel.Target{Owner: v.guard.Owner, ObjectIDs: []string{v.Comparison.Old, v.Comparison.New}, Path: v.path, Side: fmt.Sprintf("%d:%d:%s", v.mode, v.Side, v.Scope)}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: target, Guard: v.guard, Binding: binding})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() { v.repo, v.owner, v.page = nil, nil, nil }
	return e, nil
}

func (a *App) applyFileSelection(e *cmdexec.Execution) error {
	v := fileOf(e)
	if !v.guard.Matches(a.fileSelectionGuard(v, nil)) {
		return fmt.Errorf("历史目标已失效")
	}
	if a.current() == v.owner && v.owner.current() == v.page {
		a.cancelKeyboardTransfer()
	}
	if v.ready {
		return a.commitFileSelection(e, nil)
	}
	p, repo := v.page, v.repo
	chosen, _ := loadedReadingFile(p, v.path)
	selection := detailread.Selection{File: chosen}
	if p.directory != nil {
		selection.File = gitread.File{Path: v.path}
		selection.Dirs = p.directory.dirs // Published directory models are immutable.
		selection.Revision = v.Comparison.New
	}
	req := v.FileRequest(v.mode, true)
	req.Blobs = v.owner.mergeChanges.BlobHint(repo, v.Comparison, chosen)
	reader := a.fileReader()
	p.dropReading()
	binding := e.Kernel.Binding
	resources := taskResources{binding: binding, executor: binding.Executor(), sourceID: v.guard.Owner.SourceID}
	a.runTask(e, a.commands.activeTask, &p.fileJob, repo.Location(), "select-file", resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		result := reader.readSelection(ctx, repo, selection, req)
		if result.failure != nil {
			return nil, result.failure
		}
		if result.contentError != nil {
			return nil, result.contentError
		}
		if err := v.ReadingTarget.CheckWorkingFileBase(ctx, repo); err != nil {
			return nil, err
		}
		return func() {
			if err := a.commitFileSelection(e, &result); err != nil {
				e.Fail("publication_failed", err.Error())
			}
		}, nil
	})
	return nil
}

// Only this execution can publish its selected file. Failure and cancellation
// leave the previously installed directory, document, and reading pose intact.
func (a *App) commitFileSelection(e *cmdexec.Execution, result *selectedFileResult) error {
	if e == nil || fileOf(e) == nil || a.commands.active != e {
		return fmt.Errorf("文件选择缺少原执行")
	}
	v := fileOf(e)
	if !v.guard.Matches(a.fileSelectionGuard(v, nil)) {
		return fmt.Errorf("文件选择目标已变化")
	}
	p := v.page
	task := a.commands.activeTask
	if result != nil {
		if task == nil || task.Execution != e || task.Slot != &p.fileJob || task.Generation != p.fileJob.Seq || a.taskBinding != e.Kernel.Binding {
			return fmt.Errorf("文件选择读取已失效")
		}
		chosen, content := result.selection.File, result.content
		rev, path := fileSource(v.repo, v.Comparison, chosen, v.Scope, v.Side)
		if result.selection.Dirs != nil && (p.directory == nil || p.directory.key != treeKey(p)) {
			return fmt.Errorf("原文件树已变化")
		}
		if chosen.Path != v.path || content == nil || content.repo != v.repo || content.binding != e.Kernel.Binding || content.revision != rev || content.path != path {
			return fmt.Errorf("文件内容与原请求不匹配")
		}
		if !a.allowCommentPublication(v.owner, p) {
			return nil
		}
	} else if !v.ready || task != nil {
		return fmt.Errorf("缺少已读取的文件")
	}
	before := e.Kernel.Result.Target.Clone()
	before.Path = p.currentPath
	facts := []cmdkernel.Effect{{Kind: "file.selected", Before: before, After: e.Kernel.Result.Target.Clone()}}
	swap := func() cmdkernel.StateToken {
		if result != nil {
			var merged *directoryTree
			for dir, entries := range result.selection.Dirs {
				_, loaded := p.directory.dirs[dir]
				if loaded && p.directory.failed[dir] == "" {
					continue
				}
				if merged == nil {
					merged = p.directory.copy()
				}
				if !loaded {
					merged.dirs[dir] = entries
				}
				delete(merged.failed, dir)
			}
			if merged != nil {
				p.publishDirectory(merged)
			}
			if v.expansion == p.openDirs.revision {
				setFileIdentity(p, result.selection.File)
			} else {
				p.captureFilesComponentPose()
				installFileIdentity(p, result.selection.File)
			}
			result.content.install(a, p)
			rememberDetail(p)
		}
		p.detailsHidden = false
		return a.uiStateToken()
	}
	if task != nil {
		return task.Kernel.Commit(a.fileSelectionGuard(v, &task.Generation), facts, swap)
	}
	return e.Kernel.Commit(a.fileSelectionGuard(v, nil), facts, swap)
}

type UIFileRequest struct {
	RequestID string `json:"requestId"`
	Path      string `json:"path"`
	Status    string `json:"status"`
}

func (a *App) fileRequestState(s *session, p *page) *UIFileRequest {
	for i := len(a.commands.order) - 1; i >= 0; i-- {
		e := a.commands.executions[a.commands.order[i]]
		if e == nil || fileOf(e) == nil || !fileOf(e).matches(p) || !fileOf(e).guard.Matches(a.historyOwnerGuard(s, p)) {
			continue
		}
		return &UIFileRequest{RequestID: e.Result.RequestID, Path: fileOf(e).path, Status: e.Kernel.Result.Status}
	}
	return nil
}
