package app

// Cross-feature coordination. Build menu actions for a navigation target and validate them
// against the current projection.

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/navigationview"
	"xggit/internal/refname"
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
		query = p.timeline.NavigationQueryToken(&p.observations().keys)
	}
	executor, configurationErr := a.configuredExecutionForLocation(owner.repo.Location())
	errorKey := ""
	if configurationErr != nil {
		errorKey = configurationErr.Error()
	}
	// Recent observations and keyboard cursor do not alter these menu intents.
	// Applied scope, original target/ref, source and relevant preferences do.
	return cmdkernel.Key([]any{a.commandRun(), fmt.Sprintf("%p:%d", owner, owner.commandEpoch), owner.repo.Location(), current, primary, query, owner.referencesToken(), owner.current().sidebar.Filter(), owner.current().sidebar.Sort(), owner.current().sidebar.Mode(), owner.current().sidebar.Orders(), owner.current().sidebar.Collapsed(), owner.current().sidebar.FilterCollapsed(), owner.current().timeline.Included(), owner.current().timeline.Hidden(), owner.current().membership.Visible(), a.prefs.Stars[owner.repo.Identity()], executor, errorKey})
}
func (a *App) navigationMenuValid(plan *navigationMenuPlan) bool {
	if plan == nil || a.closing || plan.owner == nil || plan.run != a.commandRun() || a.current() != plan.owner || plan.owner.commandEpoch != plan.epoch || plan.owner.current() != plan.page || plan.page != nil && plan.page.commandInstance != plan.pageInstance || plan.owner.pages.Len() == 0 || plan.owner.pages.At(0) != plan.primary || plan.primary.commandInstance != plan.primaryInstance {
		return false
	}
	return a.navigationMenuToken(plan.owner) == plan.token
}
func (p *navigationMenuPlan) item(label, id string, args referenceMenuInput, disabled, checked bool) navigationview.MenuItem {
	if p.needsMenuPage(id, args.Page, commandInput{Kind: args.Kind, Panel: args.Panel}) {
		args.Page = p.page.ID()
	}
	return recordMenuItem(p, label, id, args, disabled, checked)
}
func (p *navigationMenuPlan) needsMenuPage(id, pageID string, selectors commandInput) bool {
	d, ok := findCommand(id)
	return ok && pageID == "" && p.page != nil && commandNeedsPage(d, selectors)
}
func recordMenuItem[T cmdexec.Payload](p *navigationMenuPlan, label, id string, args T, disabled, checked bool) navigationview.MenuItem {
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
				items = append(items, plan.item(a.tr(item.label), "clipboard.copy", referenceMenuInput{Repository: owner, Page: plan.page.ID(), Kind: item.kind, Target: target, Revision: cmdkernel.Key(value)}, false, false))
			}
		}
		if len(items) > 0 {
			items = append(items, navigationview.MenuItem{Separator: true})
		}
	}
	locate := referenceMenuInput{Repository: owner, Target: row.Target, Worktree: s.repo.Path}
	if plan.page != nil {
		locate.Page = plan.page.ID()
		locate.Worktree = plan.page.repo.Path
	}
	for _, ref := range s.refs {
		if ref.Name == row.Target && ref.IsCommit() {
			locate.Revision = ref.OID
			break
		}
	}
	if row.Kind == "worktree" {
		args := referenceMenuInput{Repository: owner, Path: row.Path}
		if plan.page != nil {
			args.Page = plan.page.ID()
		}
		return append(items, plan.item(a.tr("切换到此工作区"), "worktree.activate", args, plan.page == nil, false), plan.item(a.tr("定位工作区 HEAD"), "history.locate", locate, plan.primary == nil, false))
	}
	if row.Kind == "tag" {
		args := referenceMenuInput{Repository: owner, Target: row.Target, Worktree: s.repo.Path}
		if plan.page != nil {
			args.Page = plan.page.ID()
		}
		for _, ref := range s.refs {
			if ref.Name == row.Target {
				args.Revision = ref.ObjectOID
				break
			}
		}
		items = append(items, plan.item(a.tr("查看标签详情"), "tag.open", args, plan.page == nil, false))
	}
	hasHistory := refname.HasHistory(s.refs, row.Target)
	items = append(items, plan.item(a.tr("定位到提交"), "history.locate", locate, !hasHistory || plan.primary == nil, false))
	if s.current().dynamicReferences() && refname.IsReference(row.Kind) && hasHistory {
		items = append(items, plan.item(a.tr("只显示此引用的历史"), "history.scope", referenceMenuInput{Repository: owner, Mode: "only", Target: row.Target}, false, false), plan.item(a.tr("加入选定引用范围"), "history.scope", referenceMenuInput{Repository: owner, Mode: "include", Target: row.Target, Enabled: cmdexec.Bool(true)}, false, s.current().timeline.Includes(row.Target)))
		mode, label, enabled := "hide", "隐藏此引用", cmdexec.Bool(true)
		if s.current().timeline.Excludes(row.Target) {
			mode, label, enabled = "restore", "恢复此引用", nil
		}
		items = append(items, plan.item(a.tr(label), "history.scope", referenceMenuInput{Repository: owner, Mode: mode, Target: row.Target, Enabled: enabled}, false, false))
	}
	if row.Group == "收藏" || refname.IsReference(row.Kind) || row.Kind == "commit" {
		label := strings.TrimPrefix(row.Label, "★ ")
		if refname.IsReference(row.Kind) {
			label = refname.Label(row.Target)
		}
		item := bookmark.Bookmark{Kind: row.Kind, Target: row.Target, Path: row.Path, Label: label}
		items = append(items, plan.item(a.tr("收藏 / 取消收藏"), "favorite.set", referenceMenuInput{Repository: owner, Kind: item.Kind, Target: item.Target, Path: item.Path, Name: item.Label, Enabled: cmdexec.Bool(bookmark.Index(a.prefs.Stars[s.repo.Identity()], item) < 0)}, false, false))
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
		children = append(children, plan.item(a.tr(choice.label), "favorite.move", referenceMenuInput{Repository: a.repositoryCommandKey(s), Kind: item.Kind, Target: item.Target, Path: item.Path, Direction: choice.direction}, choice.disabled, false))
	}
	return []navigationview.MenuItem{{Label: a.tr("调整收藏顺序"), Children: children}, {Separator: true}}
}

type referenceMenuInput struct {
	cmdexec.Empty
	FoldersFirst    *bool  `json:"foldersFirst,omitempty"`
	StarredFirst    *bool  `json:"starredFirst,omitempty"`
	Reset           *bool  `json:"reset,omitempty"`
	Worktree        string `json:"worktree,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	Enabled         *bool  `json:"enabled,omitempty"`
	Sort            string `json:"sort,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Group           string `json:"group,omitempty"`
	Name            string `json:"name,omitempty"`
	Direction       string `json:"direction,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	Target          string `json:"target,omitempty"`
	Path            string `json:"path,omitempty"`
	Revision        string `json:"revision,omitempty"`
	Kind            string `json:"kind,omitempty"`
	Panel           string `json:"panel,omitempty"`
	Tree            string `json:"tree,omitempty"`
	Visible         *bool  `json:"visible,omitempty"`
	Expanded        *bool  `json:"expanded,omitempty"`
}
