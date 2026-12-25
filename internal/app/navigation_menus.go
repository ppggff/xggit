package app

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
	"xggit/internal/navigationview"
)

// Requests and original owners stay in Core. UI menu keys carry no executable
// payload and cannot retarget a later repository, page, reference or favorite.
type navigationMenuPlan struct {
	owner                                *session
	page, primary                        *page
	epoch, pageInstance, primaryInstance uint64
	run, token                           string
	requests                             map[string]UICommandRequest
}

func (a *App) newNavigationMenuPlan(owner *session) *navigationMenuPlan {
	p := &navigationMenuPlan{owner: owner, run: a.commandRun(), requests: map[string]UICommandRequest{}}
	if owner == nil {
		return p
	}
	p.epoch = owner.commandEpoch
	p.page = owner.current()
	if p.page != nil {
		p.pageInstance = p.page.commandInstance
	}
	if owner.pages.Len() > 0 {
		p.primary = owner.pages.At(0)
		p.primaryInstance = p.primary.commandInstance
	}
	p.token = a.navigationMenuToken(owner)
	return p
}

// Reference identity is shared by navigation and history. The detached
// copies detect replacements and in-place updates without encoding every ref
// on pointer-driven frames.
type navigationReferences struct {
	// One recent reference order for pages using the same snapshot.
	sidebarRefOrder *sidebarRefOrder
	byName          map[string]int
	tracking        []trackingRole
	remoteGroups    []string
	refs            []gitread.Ref
	worktrees       []gitread.Worktree
	token           string
}

func (s *session) referenceLookup() *navigationReferences {
	cached := &s.navigationReferences
	if cached.token == "" || !slices.Equal(cached.refs, s.refs) || !slices.Equal(cached.worktrees, s.worktrees) {
		next := navigationReferences{refs: slices.Clone(s.refs), worktrees: slices.Clone(s.worktrees), token: cmdkernel.Key([]any{s.refs, s.worktrees}), byName: make(map[string]int, len(s.refs))}
		groups := map[string]bool{}
		for i, r := range s.refs {
			next.byName[r.Name] = i
			if r.Kind == "remote" {
				groups[sidebar.GroupID(refGroup(r))] = true
			}
		}
		for id := range groups {
			next.remoteGroups = append(next.remoteGroups, id)
		}
		next.tracking = next.trackingUpstreams()
		*cached = next
	}
	return cached
}
func (s *session) navigationReferencesToken() string { return s.referenceLookup().token }

func (a *App) navigationMenuToken(owner *session) string {
	if owner == nil {
		return ""
	}
	current := ""
	if p := owner.current(); p != nil {
		current = a.pageMountScene("menu", owner, p)
	}
	primary := ""
	query := cmdkernel.Key(nil)
	if owner.pages.Len() > 0 {
		p := owner.pages.At(0)
		primary = fmt.Sprintf("%p:%d", p, p.commandInstance)
		query = p.navigationQueryToken()
	}
	executor, configurationErr := a.configuredExecutionForLocation(owner.repo.Location())
	errorKey := ""
	if configurationErr != nil {
		errorKey = configurationErr.Error()
	}
	// Recent observations and keyboard cursor do not alter these menu intents.
	// Applied scope, original target/ref, source and relevant preferences do.
	return cmdkernel.Key([]any{a.commandRun(), fmt.Sprintf("%p:%d", owner, owner.commandEpoch), owner.repo.Location(), current, primary, query, owner.navigationReferencesToken(), owner.current().sidebar.Filter(), owner.current().sidebar.Sort(), owner.current().sidebar.Mode(), owner.current().sidebar.Orders(), owner.current().sidebar.Collapsed(), owner.current().sidebar.FilterCollapsed(), owner.current().included, owner.current().hidden, owner.current().scopeRefs, a.prefs.Stars[owner.repo.Identity()], executor, errorKey})
}
func (a *App) navigationMenuValid(plan *navigationMenuPlan) bool {
	if plan == nil || a.closing || plan.owner == nil || plan.run != a.commandRun() || a.current() != plan.owner || plan.owner.commandEpoch != plan.epoch || plan.owner.current() != plan.page || plan.page != nil && plan.page.commandInstance != plan.pageInstance || plan.owner.pages.Len() == 0 || plan.owner.pages.At(0) != plan.primary || plan.primary.commandInstance != plan.primaryInstance {
		return false
	}
	return a.navigationMenuToken(plan.owner) == plan.token
}
func (p *navigationMenuPlan) item(label, id string, args cmdexec.Args, disabled, checked bool) navigationview.MenuItem {
	if d, ok := findCommand(id); ok && args.Page == "" && p.page != nil && commandNeedsPage(d, args) {
		args.Page = p.page.id
	}
	request := UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "menu"}
	key := p.token + ":" + id + ":" + cmdkernel.Key(request.Arguments)
	p.requests[key] = request
	return navigationview.MenuItem{Key: key, Label: label, Disabled: disabled, Checked: checked}
}
func (a *App) navigationReferenceMenu(plan *navigationMenuPlan, row sideRow) []navigationview.MenuItem {
	s := plan.owner
	if s == nil {
		return nil
	}
	owner := a.repositoryCommandKey(s)
	items := a.navigationFavoriteMoveMenu(plan, row)
	if plan.page != nil {
		kinds := []struct{ kind, label string }{{"ref-name", "复制引用名称"}, {"ref-full", "复制完整引用名"}}
		target := row.Target
		if row.Kind == "worktree" {
			kinds = []struct{ kind, label string }{{"worktree-path", "复制工作区路径"}}
			target = row.Path
		}
		for _, item := range kinds {
			if value, err := a.copyMetadata(s, plan.page, item.kind, target); err == nil {
				items = append(items, plan.item(a.tr(item.label), "clipboard.copy", cmdexec.Args{Repository: owner, Page: plan.page.id, Kind: item.kind, Target: target, Revision: clipboardKey(value)}, false, false))
			}
		}
		if len(items) > 0 {
			items = append(items, navigationview.MenuItem{Separator: true})
		}
	}
	locate := cmdexec.Args{Repository: owner, Target: row.Target, Worktree: s.repo.Path}
	if plan.page != nil {
		locate.Page = plan.page.id
		locate.Worktree = plan.page.repo.Path
	}
	for _, ref := range s.refs {
		if ref.Name == row.Target && ref.IsCommit() {
			locate.Revision = ref.OID
			break
		}
	}
	if row.Kind == "worktree" {
		args := cmdexec.Args{Repository: owner, Path: row.Path}
		if plan.page != nil {
			args.Page = plan.page.id
		}
		return append(items, plan.item(a.tr("切换到此工作区"), "worktree.activate", args, plan.page == nil, false), plan.item(a.tr("定位工作区 HEAD"), "history.locate", locate, plan.primary == nil, false))
	}
	if row.Kind == "tag" {
		args := cmdexec.Args{Repository: owner, Target: row.Target, Worktree: s.repo.Path}
		if plan.page != nil {
			args.Page = plan.page.id
		}
		for _, ref := range s.refs {
			if ref.Name == row.Target {
				args.Revision = ref.ObjectOID
				break
			}
		}
		items = append(items, plan.item(a.tr("查看标签详情"), "tag.open", args, plan.page == nil, false))
	}
	hasHistory := referenceHasHistory(s, row.Target)
	items = append(items, plan.item(a.tr("定位到提交"), "history.locate", locate, !hasHistory || plan.primary == nil, false))
	if s.current().dynamicReferences() && isReference(row) && hasHistory {
		items = append(items, plan.item(a.tr("只显示此引用的历史"), "history.scope", cmdexec.Args{Repository: owner, Mode: "only", Target: row.Target}, false, false), plan.item(a.tr("加入选定引用范围"), "history.scope", cmdexec.Args{Repository: owner, Mode: "include", Target: row.Target, Enabled: cmdexec.Bool(true)}, false, s.current().included[row.Target]))
		mode, label, enabled := "hide", "隐藏此引用", cmdexec.Bool(true)
		if s.current().hidden[row.Target] {
			mode, label, enabled = "restore", "恢复此引用", nil
		}
		items = append(items, plan.item(a.tr(label), "history.scope", cmdexec.Args{Repository: owner, Mode: mode, Target: row.Target, Enabled: enabled}, false, false))
	}
	if row.Group == "收藏" || isReference(row) || row.Kind == "commit" {
		label := strings.TrimPrefix(row.Label, "★ ")
		if isReference(row) {
			label = refLabel(row.Target)
		}
		item := bookmark.Bookmark{Kind: row.Kind, Target: row.Target, Path: row.Path, Label: label}
		items = append(items, plan.item(a.tr("收藏 / 取消收藏"), "favorite.set", cmdexec.Args{Repository: owner, Kind: item.Kind, Target: item.Target, Path: item.Path, Name: item.Label, Enabled: cmdexec.Bool(bookmark.Index(a.prefs.Stars[s.repo.Identity()], item) < 0)}, false, false))
	}
	return items
}
func (a *App) navigationFavoriteMoveMenu(plan *navigationMenuPlan, row sideRow) []navigationview.MenuItem {
	if row.Group != "收藏" {
		return nil
	}
	s := plan.owner
	item := sideBookmark(row)
	bookmarks := a.sortedBookmarks(s, "收藏")
	positions := visibleStarIndices(s, bookmarks)
	at := slices.Index(positions, bookmark.Index(bookmarks, item))
	var children []navigationview.MenuItem
	for _, choice := range []struct {
		label, direction string
		disabled         bool
	}{{"上移收藏", "up", at <= 0}, {"下移收藏", "down", at < 0 || at >= len(positions)-1}, {"置顶收藏", "first", at <= 0}, {"置底收藏", "last", at < 0 || at >= len(positions)-1}} {
		children = append(children, plan.item(a.tr(choice.label), "favorite.move", cmdexec.Args{Repository: a.repositoryCommandKey(s), Kind: item.Kind, Target: item.Target, Path: item.Path, Direction: choice.direction}, choice.disabled, false))
	}
	return []navigationview.MenuItem{{Label: a.tr("调整收藏顺序"), Children: children}, {Separator: true}}
}
func (a *App) navigationLayoutMenu(plan *navigationMenuPlan, sidebarToken string) []navigationview.MenuItem {
	args := cmdexec.Args{Repository: a.repositoryCommandKey(plan.owner), ProjectionToken: sidebarToken, Tree: "sidebar", Expanded: cmdexec.Bool(false)}
	collapse := plan.item(a.tr("折叠全部分组和目录"), "tree.expand", args, false, false)
	args.Expanded = cmdexec.Bool(true)
	expand := plan.item(a.tr("展开全部分组和目录"), "tree.expand", args, false, false)
	hide := plan.item(a.tr("收起侧栏"), "layout.panel", cmdexec.Args{Panel: "sidebar", Visible: cmdexec.Bool(false)}, false, false)
	return []navigationview.MenuItem{collapse, expand, {Separator: true}, hide}
}
func (a *App) navigationGroupSortMenu(plan *navigationMenuPlan, group string) []navigationview.MenuItem {
	s := plan.owner
	children := []navigationview.MenuItem{}
	if group == "STASHES" {
		children = append(children, navigationview.MenuItem{Label: a.tr("保持 Git stash 顺序"), Disabled: true})
	} else if choices := sidebar.Choices(group); len(choices) > 0 {
		configured, custom := s.current().sidebar.Order(group)
		custom = custom && slices.Contains(choices, configured.Order)
		label := "恢复默认顺序"
		if sidebar.HoldsReferences(group) {
			label = "跟随顶部默认排序"
		}
		children = append(children, plan.item(a.tr(label), "sidebar.configure", cmdexec.Args{Repository: a.repositoryCommandKey(s), Group: sidebar.GroupID(group), Reset: cmdexec.Bool(true)}, false, !custom), navigationview.MenuItem{Separator: true})
		current := s.current().sidebar.Group(group)
		for _, choice := range choices {
			children = append(children, plan.item(a.tr(choice), "sidebar.configure", cmdexec.Args{Repository: a.repositoryCommandKey(s), Group: sidebar.GroupID(group), Sort: sidebar.OrderID(choice)}, false, current.Order == choice))
		}
		if group == "BRANCHES" || strings.HasPrefix(group, "REMOTE / ") {
			children = append(children, navigationview.MenuItem{Separator: true}, plan.item(a.tr("文件夹优先"), "sidebar.configure", cmdexec.Args{Repository: a.repositoryCommandKey(s), Group: sidebar.GroupID(group), FoldersFirst: cmdexec.Bool(!current.FoldersFirst)}, false, current.FoldersFirst))
		}
		if sidebar.HoldsReferences(group) || group == "最近" {
			children = append(children, navigationview.MenuItem{Separator: true}, plan.item(a.tr("收藏优先"), "sidebar.configure", cmdexec.Args{Repository: a.repositoryCommandKey(s), Group: sidebar.GroupID(group), StarredFirst: cmdexec.Bool(!current.StarredFirst)}, false, current.StarredFirst))
		}
	}
	return children
}
func (a *App) navigationGroupMenu(plan *navigationMenuPlan, row sideRow, layoutMenu []navigationview.MenuItem) []navigationview.MenuItem {
	group := row.Group
	if row.Header {
		group = row.Target
	}
	children := a.navigationGroupSortMenu(plan, group)
	items := []navigationview.MenuItem{{Label: a.tr("分组排序"), Children: children, Disabled: len(children) == 0}, {Separator: true}}
	return append(items, layoutMenu...)
}

func (a *App) navigationScopeMenu(plan *navigationMenuPlan) []navigationview.MenuItem {
	s := plan.owner
	if !plan.page.dynamicReferences() {
		return []navigationview.MenuItem{{Label: a.tr("此页使用固定目标，不改变历史分支范围"), Disabled: true}}
	}
	owner := a.repositoryCommandKey(s)
	items := []navigationview.MenuItem{}
	if s.current().referenceMode == "all" && len(s.current().hidden) == 0 {
		items = append(items, navigationview.MenuItem{Label: a.tr("当前显示全部引用"), Disabled: true})
	}
	for _, group := range []struct {
		values       map[string]bool
		mode, prefix string
	}{{s.current().included, "include", "移出选定范围 · "}, {s.current().hidden, "hide", "取消隐藏 · "}} {
		var names []string
		for name := range group.values {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			items = append(items, plan.item(a.tr(group.prefix)+referenceKind(name, a.prefs.Language)+" · "+refLabel(name), "history.scope", cmdexec.Args{Repository: owner, Mode: group.mode, Target: name, Enabled: cmdexec.Bool(false)}, false, false))
		}
	}
	return append(items, navigationview.MenuItem{Separator: true}, plan.item(a.tr("恢复全部引用"), "history.scope", cmdexec.Args{Repository: owner, Mode: "all"}, s.current().referenceMode == "all" && len(s.current().hidden) == 0, false))
}
