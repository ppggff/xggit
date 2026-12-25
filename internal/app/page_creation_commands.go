package app

import (
	"fmt"
	"strings"

	"context"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/export"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
	"xggit/internal/searchterm"
)

func pageCreationDefinitions() []commandDefinition {
	str := func(name, title string, required bool) feature.Parameter {
		return feature.Parameter{Name: name, Title: title, Type: "string", Required: required}
	}
	def := func(id string, handler commandHandler, admission feature.Admission, undo commandUndo, contract commandContract, title, action string, args ...feature.Parameter) commandDefinition {
		args = append(args, str("repository", "仓库身份", false), str("page", "页面 ID", false))
		return commandDefinition{handler: handler, contract: contract, admission: admission, undo: undo, UICommandSpec: UICommandSpec{ID: id, Title: title, Parameters: args}, repository: true, page: true, async: true, action: action}
	}
	return []commandDefinition{
		def("comment.locate", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "跳转评论原位置", "new-search-tab", str("target", "统一列表条目 ID", true)),
		def("todo.open", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "仓库 Todo 与讨论", "new-search-tab", str("target", "事项ID", false), str("mode", "new 或留空复用", false)),
		def("history.related.open", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "在新标签页查看相关分支 / tag", "new-search-tab", str("target", "完整提交 ID", true)),
		def("stash.open", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "查看 Stash", "open-stash", str("target", "Stash 引用或提交", true)),
		def("submodule.open", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "查看子模块详情", "open-submodule", str("path", "子模块路径", true), str("revision", "提交版本", false)),
		def("comparison.pin", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availablePageCreation, stateWorkspace, feature.ResultRepository), "固定比较", "compare-commits"),
		def("artifact.open", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availablePageCreation, stateWorkspace, feature.ResultRepository), "生成 Diff 或 Patch", "open-file", feature.Parameter{Name: "kind", Title: "产物类型", Type: "string", Required: true, Enum: []string{"diff", "patch"}}, str("target", "已加载的提交 ID", false)),
		def("results.open", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availablePageCreation, stateWorkspace, feature.ResultRepository), "所选结果在新标签页打开", "new-search-tab"),
		def("identity.search", handleReadLifecycle, feature.AdmitExplicitOwner, undoFilter, contract(availableBase, stateWorkspace, feature.ResultRepository), "搜索提交身份", "search", feature.Parameter{Name: "kind", Title: "身份类型", Type: "string", Required: true, Enum: []string{"author", "committer"}}, str("query", "身份搜索内容", false), str("target", "提交 ID", false), str("name", "显示姓名", false), feature.Parameter{Name: "mode", Title: "搜索位置", Type: "string", Enum: []string{"current", "new"}}),
		def("search.replay", handleReadLifecycle, feature.AdmitExplicitOwner, undoNone, contract(availableBase, stateWorkspace, feature.ResultRepository), "执行已保存搜索", "replay-search", str("target", "搜索记录 ID", true)),
	}
}

func pageCreationCommand(id string) bool {
	switch id {
	case "ui.show", "todo.item.open", "comment.locate", "todo.open", "history.related.open", "file.history", "file.blame", "workspace.open", "code.search", "search.open", "stash.open", "submodule.open", "comparison.pin", "artifact.open", "results.open", "identity.search", "search.replay":
		return true
	}
	return false
}

// Admission is pure. Capture stable OIDs and record data before a worker starts;
// mutable sidebar labels, editable inputs and prefs are not deferred targets.
func (a *App) preparePageCreation(id string, args cmdexec.Args, s *session, p *page) (cmdexec.Args, *search.Record, error) {
	var record *search.Record
	if (id == "results.open" || id == "search.open") && p.primaryJob.Busy {
		return args, nil, fmt.Errorf("请等待读取完成")
	}
	if id != "todo.open" && id != "workspace.open" && id != "stash.open" && id != "submodule.open" && id != "search.replay" && p.restorePending() {
		return args, nil, fmt.Errorf("请等待读取完成")
	}
	switch id {
	case "todo.open":
		if args.Target != "" {
			if a.collaboration.store == nil {
				return args, nil, fmt.Errorf("协作存储不可用")
			}
			todo, ok := a.collaboration.store.Context([]string{args.Target}, nil).Todos[args.Target]
			if !ok || todo.Space != a.collaborationSpace(s) {
				return args, nil, fmt.Errorf("事项不属于该仓库")
			}
		}
	case "history.related.open":
		if !historyread.FixedRevision(args.Target) {
			return args, nil, fmt.Errorf("请选择真实提交的完整 ID")
		}
	case "file.history", "file.blame":
		if args.Revision == "" && detailTargetPending(p) {
			return args, nil, fmt.Errorf("请等待读取完成")
		}
		args.Revision, args.Path = commandFileSource(id, p, args)
		if !fileNavigationTarget(p.repo, args.Revision, args.Path) {
			return args, nil, fmt.Errorf("请选择已提交的文件版本")
		}
		if err := validateReadingPath(args.Path); err != nil {
			return args, nil, err
		}
		if id == "file.blame" && args.Path == p.currentPath && (p.file.Mode == "160000" || p.module != nil) {
			return args, nil, fmt.Errorf("子模块不支持文件 Blame")
		}
	case "workspace.open":
		if err := p.repo.Require(gitread.CapWorkingTree); err != nil {
			return args, nil, err
		}
	case "code.search":
		if args.Query == nil || *args.Query == "" {
			return args, nil, fmt.Errorf("请输入要查找的代码文本")
		}
		if args.Regexp == nil {
			args.Regexp = cmdexec.Bool(p.draft.Regexp())
		}
	case "search.open":
		if p.kind == pagekind.Search {
			if _, err := searchRowForTarget(p, args); err != nil {
				return args, nil, err
			}
		} else if !hasHistory(p) || p.row < 0 || p.row >= len(p.graph.Rows) {
			return args, nil, fmt.Errorf("请先选择历史结果")
		}
	case "stash.open":
		for _, ref := range s.stashes {
			if ref.Name == args.Target {
				args.Target = ref.OID
				break
			}
		}
		if !historyread.FixedRevision(args.Target) {
			return args, nil, fmt.Errorf("请选择已提交的文件版本")
		}
	case "submodule.open":
		if err := validateReadingPath(args.Path); err != nil {
			return args, nil, err
		}
		if args.Revision == "" {
			args.Revision = codeSearchRevision(s, p)
		}
		if !historyread.FixedRevision(args.Revision) {
			return args, nil, fmt.Errorf("请选择已提交的文件版本")
		}
	case "comparison.pin":
		if p.selected.Len() != 2 || p.Comparison.New == "" || p.Comparison.Old == "" {
			return args, nil, fmt.Errorf("请选择恰好两个提交进行比较")
		}
	case "artifact.open":
		if _, err := export.NewArtifact(artifactOrigin(p), args.Target); err != nil {
			return args, nil, err
		}
	case "results.open":
		if p.kind == pagekind.Search {
			if !hasSelectedMatch(p) {
				return args, nil, fmt.Errorf("请先选择搜索结果")
			}
		} else if !hasHistory(p) || !hasSelectedHistory(p) {
			return args, nil, fmt.Errorf("请先选择搜索结果")
		}
	case "identity.search":
		if args.Target != "" {
			if args.Query != nil || !historyread.FixedRevision(args.Target) || historyRowForMetadata(p, args.Target).OID == "" {
				return args, nil, fmt.Errorf("提交尚未读取或已不在该页面")
			}
		} else if args.Query == nil || strings.TrimSpace(*args.Query) == "" {
			return args, nil, fmt.Errorf("请输入搜索内容")
		}
		if args.Mode == "" {
			args.Mode = "new"
		}
		if args.Mode == "current" && !hasHistory(p) {
			return args, nil, fmt.Errorf("当前页面不支持历史筛选")
		}
	case "search.replay":
		for _, v := range a.prefs.Searches[recordKey(p.repo)] {
			if v.ID == args.Target {
				v.Query = v.Query.Whole()
				record = &v
				break
			}
		}
		if record == nil {
			return args, nil, fmt.Errorf("页面目标已变化，请重新选择")
		}
	}
	return args, record, nil
}

func (a *App) applyPageCreation(v *readLifecycleIntent) error {
	s, p, args := v.owner, v.origin, v.args
	switch v.route {
	case "ui.show", "todo.item.open":
		return a.applyCLIShow(v)
	case "comment.locate":
		return a.openCollaborationLocation(v)
	case "todo.open":
		if args.Target != "" {
			if a.collaboration.store == nil {
				return fmt.Errorf("协作存储不可用")
			}
			t, ok := a.collaboration.store.Context([]string{args.Target}, nil).Todos[args.Target]
			if !ok || t.Space != a.collaborationSpace(s) {
				return fmt.Errorf("事项不属于该仓库")
			}
		}
		return a.openTodoPage(s, p, args.Target, args.Mode == "new")
	case "history.related.open":
		a.openRelatedReferences(s, p, args.Target)
	case "file.history", "file.blame":
		kind := pagekind.File
		if v.route == "file.blame" {
			kind = pagekind.Blame
		}
		a.filePage(s, p, args.Revision, args.Path, kind)
	case "workspace.open":
		a.working(s, p)
	case "code.search":
		a.codeSearch(s, &page{pageQueryState: pageQueryState{draft: historyread.NewDraft().WithText(*args.Query).WithRegexp(*args.Regexp)}, pageState: pageState{repo: p.repo, kind: p.kind, ReadingTarget: p.ReadingTarget, sourceRev: p.sourceRev}})
	case "search.open":
		if p.kind == pagekind.Search {
			row, _ := searchRowForTarget(p, args)
			return a.openMatchedFile(v, p.matches[row])
		}
		return fmt.Errorf("缺少历史结果消息准备合同")
	case "stash.open":
		a.stashPage(s, p, args.Target)
	case "submodule.open":
		a.openSubmodulePage(s, p, args.Revision, args.Path)
	case "comparison.pin":
		q := newReadingPage(p.repo, "比较", readingLoad{ReadingTarget: readtarget.ReadingTarget{Comparison: p.Comparison}, commit: p.commit, endpoints: p.comparisonCommitPair()})
		if a.addReadingPage(s, q) {
			a.readCommandDetail(a.commands.active, q)
		}
	case "artifact.open":
		if v.artifact == nil {
			return fmt.Errorf("缺少产物准备合同")
		}
		a.artifactPage(s, v.artifact, args.Kind)
	case "results.open":
		if p.kind == pagekind.Search {
			a.selectedSearchTab(s, p)
		} else {
			a.selectedHistoryTab(s, p)
		}
	case "identity.search":
		if args.Target != "" {
			row := historyRowForMetadata(p, args.Target)
			return a.readHistoryMetadata(a.commands.active, historyMetadataRequest{owner: s, page: p, row: row}, func(co gitread.Commit) error {
				id := co.Identity()
				name, email := co.Author, id.Email
				if args.Kind == "committer" {
					name, email = id.Committer, id.CommitterEmail
				}
				if strings.TrimSpace(name+email) == "" {
					return fmt.Errorf("请输入搜索内容")
				}
				args.Name, args.Query = name, cmdexec.Text(identityQuery(name, email))
				a.applyIdentitySearch(s, p, args)
				return nil
			})
		}
		a.applyIdentitySearch(s, p, args)
	case "search.replay":
		a.replaySearch(s, p, *v.record)
	}
	return nil
}

func (a *App) pageCommandArguments(s *session, p *page) cmdexec.Args {
	return cmdexec.Args{Repository: a.repositoryCommandKey(s), Page: p.id}
}

func (a *App) invokePageCommand(id, source string, s *session, p *page, args cmdexec.Args) {
	args.Repository, args.Page = a.repositoryCommandKey(s), p.id
	a.invokeCommand(id, source, args)
}

type UISearchRecordState struct {
	ID       string `json:"id"`
	Worktree string `json:"worktree"`
	Revision string `json:"revision,omitempty"`
	Mode     string `json:"mode"`
	Kind     string `json:"kind"`
	Text     string `json:"text"`
	Starred  bool   `json:"starred"`
}

func (a *App) searchRecordStates(s *session) ([]UISearchRecordState, int) {
	items := a.prefs.Searches[recordKey(s.repo)]
	out := make([]UISearchRecordState, 0, min(128, len(items)))
	for _, v := range items[:min(128, len(items))] {
		out = append(out, UISearchRecordState{ID: v.ID, Worktree: v.Worktree, Revision: v.Revision, Mode: v.Mode, Kind: v.Query.Kind, Text: boundedRecentLabel(v.Query.Text), Starred: v.Starred})
	}
	return out, len(items)
}

func (a *App) historySearchCreatesPage(args cmdexec.Args) bool {
	if args.Mode != "" {
		return false
	}
	if args.Kind != "" {
		return searchterm.Kind(args.Kind) == "版本代码"
	}
	return a.current() != nil && a.current().current() != nil && a.current().current().draft.Kind() == "版本代码"
}

func (a *App) resolveSidebarPageCreation(args cmdexec.Args) (*readLifecycleIntent, error) {
	if args.Direction != "activate" {
		return nil, nil
	}
	s := a.current()
	if s == nil {
		return nil, nil
	}
	key := args.Target
	if key == "" {
		key = s.current().sidebar.Cursor()
	}
	rows, _ := a.sidebarRowsSnapshot(s)
	for _, row := range rows {
		if sidebarRowKey(row) != key || row.Header || row.Folder {
			continue
		}
		id, target := "", cmdexec.Args{Repository: a.repositoryCommandKey(s)}
		switch row.Kind {
		case "working":
			id = "workspace.open"
		case "stash":
			id = "stash.open"
			target.Target = row.Target
		case "submodule":
			id = "submodule.open"
			target.Path = row.Path
			target.Revision = s.repo.Head
		case "file", "blame":
			id = "file.history"
			if row.Kind == "blame" {
				id = "file.blame"
			}
			target.Path = row.Path
			target.Revision = row.Target
		case "worktree":
			id = "worktree.activate"
			target.Path = row.Path
		}
		if id == "" {
			return nil, nil
		}
		v, err := a.resolveReadLifecycle(id, target)
		if err != nil {
			return nil, err
		}
		v.id, v.sideKey, v.state.Operation = "sidebar.navigate", key, "sidebar.navigate"
		return v, nil
	}
	return nil, nil
}

func (a *App) applyPageSidebarCursor(e *cmdexec.Execution) error {
	v := lifecycleOf(e)
	if !v.originGuard.Matches(a.liveOpenPageGuard(v.owner, v.origin)) {
		return fmt.Errorf("页面目标已变化，请重新选择")
	}
	rows, _ := a.sidebarRowsSnapshot(v.owner)
	for i, row := range rows {
		if sidebarRowKey(row) != v.sideKey {
			continue
		}
		before := cmdkernel.Target{Owner: v.guard.Owner, Reference: v.owner.current().sidebar.Cursor()}
		after := before
		after.Reference = v.sideKey
		return e.Kernel.Commit(v.guard, []cmdkernel.Effect{{Kind: "sidebar.cursor.applied", Before: before, After: after}}, func() cmdkernel.StateToken {
			v.owner.current().sidebarRows = rows
			v.owner.current().sideCursor = i
			v.owner.current().sidebar = v.owner.current().sidebar.WithCursor(v.sideKey)
			return a.uiStateToken()
		})
	}
	return fmt.Errorf("页面目标已变化，请重新选择")
}

// Reuse the addressed Todo tab when there are several in the same repository.
func (s *session) todoDestination(origin *page) *page {
	if origin.todo != nil {
		return origin
	}
	for _, p := range s.pages.All() {
		if p.todo != nil {
			return p
		}
	}
	return nil
}

func (a *App) openTodoPage(s *session, origin *page, target string, newTab bool) error {
	_, err := a.openTodoPageDestination(s, origin, target, newTab, "")
	return err
}

func (a *App) openTodoPageDestination(s *session, origin *page, target string, newTab bool, comment string) (*page, error) {
	if !newTab {
		if dest := s.todoDestination(origin); dest != nil {
			plan, err := a.preparePageOpen(s, origin, pageOpenPlan{destination: dest, activate: true})
			if err != nil {
				return nil, err
			}
			before, after := a.lifecycleValue(s, origin, origin.repo, "reading"), a.lifecycleValue(s, dest, dest.repo, "activated")
			a.publishReadLifecycle(a.commands.active, "page.activated", before, after, func() {
				plan.install()
				if target != "" {
					dest.selectTodoEntry(target)
					if comment != "" {
						dest.selectTodoComment(target, comment)
					}
				}
			})
			return dest, nil
		}
	}
	dest := newPage(origin.repo, "Todo", pagekind.Todo)
	dest.selectTodoEntry(target)
	if comment != "" {
		dest.selectTodoComment(target, comment)
	}
	restorePageSidebar(dest, capturePageSidebar(origin))
	if !a.addPage(s, dest) {
		return nil, fmt.Errorf("无法打开目标 Todo 页面")
	}
	return dest, nil
}

func (a *App) openSubmodulePage(s *session, source *page, revision, path string) {
	r := source.repo
	a.taskRepo(&source.sourceJob, r, "inspect-submodule", func(ctx context.Context) (func(), error) {
		entry, err := r.FileEntry(ctx, revision, path)
		if err != nil {
			return nil, err
		}
		if entry.Mode != "160000" {
			return nil, fmt.Errorf("该路径不是子模块")
		}
		return func() {
			p := newReadingPage(r, "Submodule · "+path, readingLoad{ReadingTarget: readtarget.ReadingTarget{Comparison: gitread.Comparison{New: revision}}, mode: 1, files: []gitread.File{{Path: path, Mode: "160000", Status: "submodule"}}})
			if !a.addReadingPage(s, p) {
				return
			}
			a.loadFile(p, p.files[0])
		}, nil
	})
}
