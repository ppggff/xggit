package app

import (
	"context"
	"encoding/hex"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"xggit/internal/operation"
	"xggit/internal/workspacenav"
)

// Scalar facts describe applied preferences, never full search queries, lists,
// session snapshots or executable Undo data.
type commandKernelFavorite struct {
	Kind    string `json:"kind"`
	Target  string `json:"target"`
	Path    string `json:"path,omitempty"`
	Present bool   `json:"present"`
	Index   int    `json:"index"`
	Count   int    `json:"count"`
	Key     string `json:"key"`
}
type commandKernelSearchRecord struct {
	ID      string `json:"id,omitempty"`
	Present bool   `json:"present"`
	Starred bool   `json:"starred"`
	Count   int    `json:"count"`
	Key     string `json:"key"`
}
type commandKernelSidebar struct {
	Sort         string `json:"sort"`
	Mode         string `json:"mode"`
	FilterKey    string `json:"filterKey"`
	FilterBytes  int    `json:"filterBytes"`
	Group        string `json:"group,omitempty"`
	Order        string `json:"order,omitempty"`
	Override     bool   `json:"override"`
	FoldersFirst bool   `json:"foldersFirst"`
	StarredFirst bool   `json:"starredFirst"`
	Key          string `json:"key"`
}
type repositoryPreferenceIntent struct {
	page   *page
	id     string
	args   uiCommandArgs
	owner  *session
	guard  commandKernelGuard
	target commandKernelTarget
}
type repositoryPreferencePlan struct {
	before, after commandKernelTarget
	kind          string
	stored        *prefs
	swap          func()
	undo          *undoCommand
	favoriteOrder *sidebarOrder
	changed       bool
}

func repositoryPreferenceCommand(id string) bool {
	return id == "favorite.set" || id == "favorite.move" || id == "search.record.manage" || id == "sidebar.configure"
}
func preferenceKey(v any) string {
	sum := uiStateFingerprint(v)
	return hex.EncodeToString(sum[:])
}
func (a *App) repositoryPreferenceGuard(s *session) commandKernelGuard {
	if s.commandEpoch == 0 {
		s.commandEpoch = historyCommandIdentity.Add(1)
	}
	owner := commandKernelOwner{RepoIdentity: s.repo.Identity(), Worktree: s.repo.Path}
	if ref, ok := a.catalogRefForSession(s); ok {
		owner.SourceID = ref.SourceID
	}
	return commandKernelGuard{Owner: owner, SourceEpoch: s.commandEpoch}
}
func (a *App) liveRepositoryPreferenceGuard(s *session) commandKernelGuard {
	if s != nil && a.sessions.Contains(s) {
		return a.repositoryPreferenceGuard(s)
	}
	return commandKernelGuard{}
}
func (a *App) resolveRepositoryPreference(id string, args uiCommandArgs) (*repositoryPreferenceIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if a.workspaceModalOpen() {
		return nil, fmt.Errorf("请先关闭当前面板")
	}
	s := a.current()
	if args.Repository != "" {
		s = nil
		for _, candidate := range a.sessions.All() {
			if a.catalogSessionMatches(candidate, args.Repository) {
				if s != nil {
					return nil, fmt.Errorf("仓库目标不唯一，请指定来源")
				}
				s = candidate
			}
		}
	}
	if s == nil || s.repo == nil || s.current() == nil {
		return nil, fmt.Errorf("目标仓库或页面已关闭，请重新选择")
	}
	if s.unavailable != nil {
		return nil, fmt.Errorf("仓库暂不可用，请重试")
	}
	v := &repositoryPreferenceIntent{id: id, args: args, owner: s, guard: a.repositoryPreferenceGuard(s)}
	if id == "sidebar.configure" {
		var err error
		s, v.page, err = a.commandOwnerPage(args, func(p *page) bool { return p != nil })
		if err != nil {
			return nil, err
		}
		v.owner = s
		v.guard = a.liveOpenPageGuard(s, v.page)
		if v.guard.PageIncarnation == 0 {
			return nil, fmt.Errorf("目标页面已关闭")
		}
	}
	plan, err := a.repositoryPreferencePlan(v)
	if err != nil {
		return nil, err
	}
	v.target = plan.after
	return v, nil
}
func (a *App) newRepositoryPreferenceExecution(result UICommandResult, v *repositoryPreferenceIntent) (*uiCommandExecution, error) {
	k, err := startCommandKernel(context.Background(), commandKernelStart{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: v.guard, Target: v.target})
	if err != nil {
		return nil, err
	}
	e := &uiCommandExecution{result: result, kernel: k, preferences: v}
	k.onTerminal = func() { v.owner = nil; v.args = uiCommandArgs{}; v.target = commandKernelTarget{} }
	return e, nil
}
func favoriteSummary(xs []Bookmark, b Bookmark) *commandKernelFavorite {
	i := bookmarkIndex(xs, b)
	return &commandKernelFavorite{Kind: b.Kind, Target: b.Target, Path: b.Path, Present: i >= 0, Index: i, Count: len(xs), Key: preferenceKey(xs)}
}
func searchRecordSummary(xs []searchRecord, id string) *commandKernelSearchRecord {
	v := &commandKernelSearchRecord{ID: id, Count: len(xs), Key: preferenceKey(xs)}
	for _, r := range xs {
		if r.ID == id {
			v.Present, v.Starred = true, r.Starred
			break
		}
	}
	return v
}
func sidebarSortID(v string) string {
	return map[string]string{"名称": "name", "最近提交": "recent", "文件夹优先 · 名称": "folders-name", "文件夹优先 · 最近提交": "folders-recent"}[normalizedSidebarSort(v)]
}
func sidebarModeID(s *session) string {
	return map[string]string{"全部": "all", "仅引用": "references", "选定引用": "selected", "隐藏的": "hidden"}[sidebarMode(s)]
}
func sidebarGroupID(group string) string {
	if strings.HasPrefix(group, "REMOTE / ") {
		return "remote:" + strings.TrimPrefix(group, "REMOTE / ")
	}
	return map[string]string{"收藏": "favorites", "最近": "recent", "WORKTREES": "worktrees", "BRANCHES": "branches", "TAGS": "tags", "SUBMODULES · 工作区 HEAD": "submodules"}[group]
}
func sidebarGroupName(id string) string {
	if strings.HasPrefix(id, "remote:") && len(id) > len("remote:") {
		return "REMOTE / " + strings.TrimPrefix(id, "remote:")
	}
	return map[string]string{"favorites": "收藏", "recent": "最近", "worktrees": "WORKTREES", "branches": "BRANCHES", "tags": "TAGS", "submodules": "SUBMODULES · 工作区 HEAD"}[id]
}
func sidebarOrderID(order string) string {
	switch order {
	case "自定义顺序":
		return "custom"
	case "默认顺序":
		return "default"
	case "名称":
		return "name"
	case "类型":
		return "type"
	case "最近访问", "最近提交", "最近更新":
		return "recent"
	case "路径":
		return "path"
	case "当前工作区优先":
		return "current"
	}
	return ""
}
func sidebarSummary(s *session, group string) *commandKernelSidebar {
	v := &commandKernelSidebar{Sort: sidebarSortID(s.current().sideSort), Order: sidebarBaseOrder(s.current().sideSort), FoldersFirst: sidebarFoldersFirst(s.current().sideSort), Mode: sidebarModeID(s), FilterBytes: len(s.current().sideFilter), FilterKey: preferenceKey(s.current().sideFilter), Group: sidebarGroupID(group)}
	if group != "" {
		o := groupOrder(s, group)
		_, v.Override = s.current().groupSort[group]
		v.Order, v.FoldersFirst, v.StarredFirst = sidebarOrderID(o.Order), o.FoldersFirst, o.StarredFirst
	}
	v.Key = preferenceKey(struct {
		Filter, Sort, Mode string
		Groups             map[string]sidebarOrder
		Filtered           map[string]bool
	}{s.current().sideFilter, normalizedSidebarSort(s.current().sideSort), sidebarMode(s), s.current().groupSort, s.current().filterCollapsed})
	return v
}

func (a *App) repositoryPreferencePlan(v *repositoryPreferenceIntent) (*repositoryPreferencePlan, error) {
	s, args := v.owner, v.args
	if v.page != nil {
		context := sidebarContext(s, v.page)
		s = &context
	}
	p := &repositoryPreferencePlan{swap: func() {}}
	p.before.Owner, p.after.Owner = v.guard.Owner, v.guard.Owner
	fail := func() (*repositoryPreferencePlan, error) { return nil, fmt.Errorf("偏好操作参数无效") }
	switch v.id {
	case "favorite.set", "favorite.move":
		if !slices.Contains([]string{"branch", "remote", "tag", "commit", "file", "blame", "stash"}, args.Kind) || args.Target == "" {
			return fail()
		}
		b := Bookmark{Kind: args.Kind, Target: args.Target, Path: args.Path, Label: args.Name}
		key := s.repo.Identity()
		old := a.prefs.Stars[key]
		next := slices.Clone(old)
		index := bookmarkIndex(old, b)
		var order *sidebarOrder
		if v.id == "favorite.set" {
			if args.Enabled == nil {
				return fail()
			}
			if *args.Enabled && index < 0 {
				if b.Label == "" {
					b.Label = refLabel(b.Target)
				}
				next = append(next, b)
			} else if !*args.Enabled && index >= 0 {
				next = slices.Delete(next, index, index+1)
			}
			if (index >= 0) != *args.Enabled {
				saved := b
				if index >= 0 {
					saved = old[index]
				} else {
					index = len(old)
				}
				p.undo = &undoCommand{kind: "favorite", bookmark: saved, wasStarred: bookmarkIndex(old, b) >= 0, starIndex: index}
			}
		} else {
			if index < 0 || !slices.Contains([]string{"up", "down", "first", "last"}, args.Direction) {
				return fail()
			}
			next = a.sortedBookmarks(s, "收藏")
			positions := visibleStarIndices(s, next)
			at := slices.Index(positions, starPosition(next, b))
			if at < 0 {
				return nil, fmt.Errorf("收藏不在当前侧栏范围内")
			}
			to := map[string]int{"up": max(0, at-1), "down": min(len(positions)-1, at+1), "first": 0, "last": len(positions) - 1}[args.Direction]
			if at == to {
				p.before.Favorite = favoriteSummary(old, b)
				p.after = p.before
				return p, nil
			}
			visible := make([]Bookmark, 0, len(positions))
			for _, pos := range positions {
				visible = append(visible, next[pos])
			}
			item := visible[at]
			visible = slices.Delete(visible, at, at+1)
			visible = slices.Insert(visible, to, item)
			for n, pos := range positions {
				next[pos] = visible[n]
			}
			o := sidebarOrder{Order: "自定义顺序"}
			order = &o
		}
		p.before.Favorite, p.after.Favorite = favoriteSummary(old, b), favoriteSummary(next, b)
		p.kind = "favorite.applied"
		p.changed = !reflect.DeepEqual(old, next)
		stored := a.prefs
		stored.Stars = maps.Clone(a.prefs.Stars)
		if stored.Stars == nil {
			stored.Stars = map[string][]Bookmark{}
		}
		stored.Stars[key] = next
		p.stored = &stored
		if order != nil {
			p.favoriteOrder = order
			p.before.Sidebar = sidebarSummary(s, "收藏")
			model := &session{pages: workspacenav.Of(newPage(nil, "history", "history"))}
			model.current().sideSort = s.current().sideSort
			model.current().sideMode = s.current().sideMode
			model.current().sideFilter = s.current().sideFilter
			model.current().groupSort = maps.Clone(s.current().groupSort)
			model.current().filterCollapsed = s.current().filterCollapsed
			if model.current().groupSort == nil {
				model.current().groupSort = map[string]sidebarOrder{}
			}
			model.current().groupSort["收藏"] = *order
			p.after.Sidebar = sidebarSummary(model, "收藏")
			p.swap = func() { a.prefs.Stars = stored.Stars; s.current().groupSort = model.current().groupSort }
		} else {
			p.swap = func() { a.prefs.Stars = stored.Stars }
		}
	case "search.record.manage":
		if !slices.Contains([]string{"star", "unstar", "delete", "clear-recent"}, args.Mode) || (args.Mode == "clear-recent") != (args.Target == "") {
			return fail()
		}
		key := recordKey(s.repo)
		old := a.prefs.Searches[key]
		if args.Mode != "clear-recent" && !slices.ContainsFunc(old, func(r searchRecord) bool { return r.ID == args.Target }) {
			return nil, fmt.Errorf("搜索记录已不存在")
		}
		next := slices.Clone(old)
		next = next[:0]
		for _, r := range old {
			if args.Mode == "clear-recent" && !r.Starred || r.ID == args.Target && args.Mode == "delete" {
				continue
			}
			if r.ID == args.Target && (args.Mode == "star" || args.Mode == "unstar") {
				r.Starred = args.Mode == "star"
			}
			next = append(next, r)
		}
		p.before.SearchRecord, p.after.SearchRecord = searchRecordSummary(old, args.Target), searchRecordSummary(next, args.Target)
		p.kind, p.changed = "search.record.applied", !reflect.DeepEqual(old, next)
		stored := a.prefs
		stored.Searches = maps.Clone(a.prefs.Searches)
		if stored.Searches == nil {
			stored.Searches = map[string][]searchRecord{}
		}
		stored.Searches[key] = next
		p.stored = &stored
		p.swap = func() { a.prefs.Searches = stored.Searches }
	case "sidebar.configure":
		if args.Query == nil && args.Mode == "" && args.Sort == "" && args.Group == "" && args.FoldersFirst == nil {
			return fail()
		}
		model := &session{pages: workspacenav.Of(newPage(nil, "history", "history"))}
		model.current().sideFilter = s.current().sideFilter
		model.current().sideSort = s.current().sideSort
		model.current().sideMode = s.current().sideMode
		model.current().groupSort = maps.Clone(s.current().groupSort)
		model.current().filterCollapsed = s.current().filterCollapsed
		group := sidebarGroupName(args.Group)
		if args.Group != "" {
			if group == "" || args.Query != nil || args.Mode != "" {
				return fail()
			}
			if args.Reset != nil && *args.Reset {
				if args.Sort != "" || args.FoldersFirst != nil || args.StarredFirst != nil {
					return fail()
				}
				delete(model.current().groupSort, group)
			} else {
				if model.current().groupSort == nil {
					model.current().groupSort = map[string]sidebarOrder{}
				}
				if args.Sort == "" && args.FoldersFirst == nil && args.StarredFirst == nil {
					return fail()
				}
				o := groupOrder(s, group)
				if args.Sort != "" {
					found := false
					for _, choice := range groupOrders(group) {
						if sidebarOrderID(choice) == args.Sort {
							o.Order = choice
							found = true
							break
						}
					}
					if !found {
						return fail()
					}
				}
				if args.FoldersFirst != nil {
					if group != "BRANCHES" && !strings.HasPrefix(group, "REMOTE / ") {
						return fail()
					}
					o.FoldersFirst = *args.FoldersFirst
				}
				if args.StarredFirst != nil {
					if !refSortGroup(group) && group != "最近" {
						return fail()
					}
					o.StarredFirst = *args.StarredFirst
				}
				model.current().groupSort[group] = o
			}
		} else {
			if args.Reset != nil || args.StarredFirst != nil {
				return fail()
			}
			if args.Query != nil {
				model.current().sideFilter = *args.Query
				if model.current().sideFilter != s.current().sideFilter {
					model.current().filterCollapsed = nil
				}
			}
			if args.Mode != "" {
				mode := map[string]string{"all": "全部", "references": "仅引用", "selected": "选定引用", "hidden": "隐藏的"}[args.Mode]
				if mode == "" {
					return fail()
				}
				model.current().sideMode = mode
			}
			if args.Sort != "" || args.FoldersFirst != nil {
				order, ok := updatedSidebarSort(s.current().sideSort, args.Sort, args.FoldersFirst)
				if !ok {
					return fail()
				}
				model.current().sideSort = order
			}
		}
		p.before.Sidebar, p.after.Sidebar = sidebarSummary(s, group), sidebarSummary(model, group)
		p.kind, p.changed = "sidebar.preferences.applied", p.before.Sidebar.Key != p.after.Sidebar.Key
		p.swap = func() {
			s.current().sideFilter, s.current().sideSort, s.current().sideMode = model.current().sideFilter, model.current().sideSort, model.current().sideMode
			s.current().groupSort, s.current().filterCollapsed = model.current().groupSort, model.current().filterCollapsed
		}
	default:
		return fail()
	}
	return p, nil
}

func (a *App) applyRepositoryPreference(e *uiCommandExecution) error {
	v := e.preferences
	live := a.liveRepositoryPreferenceGuard(v.owner)
	if v.page != nil {
		live = a.liveOpenPageGuard(v.owner, v.page)
	}
	if !v.guard.matches(live) {
		return fmt.Errorf("仓库目标已变化，请重新选择")
	}
	// Undo cleanup may have restored its prior state. Transform that actual
	// state, not the speculative values used to validate admission.
	p, err := a.repositoryPreferencePlan(v)
	if err != nil {
		return err
	}
	if !p.changed {
		return nil
	}
	if p.undo != nil && e.undoProjection == nil {
		return fmt.Errorf("缺少原收藏撤销发布合同")
	}
	if err = e.kernel.requireEffects(p.kind); err != nil {
		return err
	}
	if p.stored != nil {
		if v.id == "favorite.set" || v.id == "favorite.move" {
			err = a.persistForwardFavorite(e, p)
		} else {
			err = a.persistPrefs(*p.stored)
		}
		if err != nil {
			return fmt.Errorf("保存设置失败：%w", err)
		}
	}
	err = e.kernel.commit(live, []commandKernelEffect{{Kind: p.kind, Before: p.before, After: p.after}}, func() UIStateToken {
		p.swap()
		if p.undo != nil {
			e.stageUndo(v.owner, *p.undo)
		}
		return a.uiStateToken()
	})
	if err != nil {
		return err
	}
	if v.id == "favorite.set" || v.id == "favorite.move" {
		if err = a.checkpoint(true); err != nil {
			return fmt.Errorf("收藏已应用，保存配对会话失败：%w", err)
		}
	} else if v.id == "sidebar.configure" {
		a.captureSessions()
		a.save()
	}
	return nil
}

func (a *App) persistForwardFavorite(e *uiCommandExecution, plan *repositoryPreferencePlan) error {
	v := e.preferences
	if v == nil || plan == nil || plan.stored == nil || plan.kind != "favorite.applied" || v.id != "favorite.set" && v.id != "favorite.move" {
		return fmt.Errorf("缺少原收藏保存合同")
	}
	pair, err := a.preparePairedPreferenceSnapshot(*plan.stored)
	if err != nil {
		return err
	}
	index := a.sessions.IndexOf(v.owner)
	if index < 0 || index >= len(pair.after.Sessions) {
		return fmt.Errorf("原收藏仓库未包含在快照")
	}
	next := &pair.after.Sessions[index]
	if plan.undo != nil {
		// The same real payload/ID is staged on live publication. Recovery has
		// no receipt yet, so it must not invent an origin/latest observation.
		if plan.undo.id == "" {
			plan.undo.id = operation.Token()
		}
		candidate := &session{undo: undoHistory{past: loadUndo(next.Undo), future: loadUndo(next.Redo), busy: v.owner.undo.busy}}
		candidate.pushUndo(*plan.undo)
		next.Undo, next.Redo = saveUndo(candidate.undo.past), saveUndo(candidate.undo.future)
	}
	if plan.favoriteOrder != nil {
		if next.GroupSort == nil {
			next.GroupSort = map[string]sidebarOrder{}
		}
		next.GroupSort["收藏"] = *plan.favoriteOrder
	}
	markPairedSequenceEffect(&pair.after, e.result)
	return a.writePairedPreferenceSnapshot(pair)
}

func (a *App) invokeFavorite(s *session, b Bookmark, source string) {
	a.invokeCommand("favorite.set", source, uiCommandArgs{Repository: a.repositoryCommandKey(s), Kind: b.Kind, Target: b.Target, Path: b.Path, Name: b.Label, Enabled: uiBool(bookmarkIndex(a.prefs.Stars[s.repo.Identity()], b) < 0)})
}
