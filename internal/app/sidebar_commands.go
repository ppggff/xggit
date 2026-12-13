package app

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"xggit/internal/gitread"
	"xggit/internal/sessionstate"
	"xggit/internal/sidebarstate"
)

// Only detached row and expansion values leave the projection builder. In
// particular, its temporary session copy is never returned to a UI caller.
type sidebarRowsView struct {
	collapsed, filterCollapsed map[string]bool
	filtered                   bool
}

func (v sidebarRowsView) closed(key string) bool {
	if v.filtered {
		return v.filterCollapsed[key]
	}
	return v.collapsed[key]
}
func (v sidebarRowsView) active() map[string]bool {
	if v.filtered {
		return v.filterCollapsed
	}
	return v.collapsed
}

func (a *App) sideRows(s *session) []sideRow { return a.cachedSidebarRows(s, nil).rows }
func (a *App) sidebarRowsSnapshot(s *session) ([]sideRow, sidebarRowsView) {
	cached := a.cachedSidebarRows(s, nil)
	detached := sidebarRowsView{collapsed: maps.Clone(cached.view.collapsed), filterCollapsed: maps.Clone(cached.view.filterCollapsed), filtered: cached.view.filtered}
	return slices.Clone(cached.rows), detached
}

type sidebarRowsProjection struct {
	labelFocus map[int]int
	key        string
	rows       []sideRow
	view       sidebarRowsView
}

// A workspace observation supplies the repository snapshot once for all its
// pages. Independent callers pass nil and check the live refs on every query.
func (a *App) cachedSidebarRows(s *session, refs *navigationReferences) sidebarRowsProjection {
	if s == nil || s.current() == nil {
		return sidebarRowsProjection{}
	}
	if refs == nil {
		refs = s.referenceLookup()
	}
	// sidebarAllows also depends on whether this page follows the whole
	// reference set, a selection or a fixed revision.
	var scope any
	switch sidebarMode(s) {
	case "仅引用":
		scope = s.current().scopeRefs
	case "选定引用":
		if s.current().dynamicReferences() {
			scope = s.current().referenceMode
		}
	}
	key := preferenceKey([]any{refs.token, s.current().repo.Path, s.current().repo.Head, s.current().repo.Branch, s.current().repo.Capability(gitread.CapWorkingTree).Available,
		s.current().sideFilter, s.current().sideSort, s.current().sideMode, s.current().groupSort, s.current().collapsed, s.current().filterCollapsed,
		s.current().included, s.current().hidden, scope, a.prefs.Stars[s.repo.Identity()], a.prefs.Recent[s.repo.Identity()],
		s.stashes, s.modules, a.prefs.HashLength})
	if cached := s.current().sidebarRowsProjection; cached.key == key {
		return cached
	}
	view := detachedSidebarContext(s)
	view.current().collapsed, view.current().filterCollapsed = maps.Clone(s.current().collapsed), maps.Clone(s.current().filterCollapsed)
	rows := a.buildSidebarRows(&view, a.sortedRefs(s))
	s.current().sidebarRowsProjection = sidebarRowsProjection{key: key, rows: rows, labelFocus: branchLabelFocus(rows, s.current().sideFilter), view: sidebarRowsView{collapsed: view.current().collapsed, filterCollapsed: view.current().filterCollapsed, filtered: s.current().sideFilter != ""}}
	return s.current().sidebarRowsProjection
}
func (a *App) sidebarContainerRows(s *session, rows []sideRow, view sidebarRowsView) []sidebarstate.Row {
	expanded := detachedSidebarContext(s)
	expanded.current().collapsed, expanded.current().filterCollapsed = map[string]bool{}, map[string]bool{}
	for key := range view.collapsed {
		expanded.current().collapsed[key] = false
	}
	for _, row := range rows {
		if row.Header {
			expanded.current().collapsed[row.Target] = false
		}
	}
	all := a.buildSidebarRows(&expanded, a.sortedRefs(s))
	var out []sidebarstate.Row
	for _, row := range all {
		if row.Header || row.Folder {
			out = append(out, sidebarstate.Row{Key: sidebarRowKey(row), Target: row.Target, Container: true})
		}
	}
	return out
}
func (a *App) sidebarProjectionToken(s *session) string {
	return a.sidebarTokenForRows(s, a.cachedSidebarRows(s, nil).key)
}
func (a *App) sidebarTokenForRows(s *session, rowsKey string) string {
	if s == nil {
		return ""
	}
	return a.sidebarPageTokenForRows(s, s.current(), rowsKey)
}
func (a *App) sidebarPageTokenForRows(s *session, p *page, rowsKey string) string {
	if s == nil || p == nil {
		return ""
	}
	return preferenceKey([]any{a.commands.run, s.commandEpoch, fmt.Sprintf("%p:%p", s, p), p.commandInstance, p.repo.Identity(), p.repo.Path, p.repo.Head, rowsKey, p.sideCursorKey})
}
func (a *App) sidebarPageToken(s *session, p *page) string {
	if s == nil || p == nil {
		return ""
	}
	context := sidebarContext(s, p)
	return a.sidebarPageTokenForRows(s, p, a.cachedSidebarRows(&context, nil).key)
}

type commandKernelSidebarInteraction struct {
	Cursor       string `json:"cursor"`
	Filtered     bool   `json:"filtered"`
	VisibleRows  int    `json:"visibleRows"`
	ClosedCount  int    `json:"closedCount"`
	ExpansionKey string `json:"expansionKey"`
}

func sidebarInteractionValue(cursor string, rows []sideRow, closed map[string]bool, filtered bool) *commandKernelSidebarInteraction {
	value := &commandKernelSidebarInteraction{Cursor: cursor, Filtered: filtered, VisibleRows: len(rows), ExpansionKey: preferenceKey(closed)}
	for _, on := range closed {
		if on {
			value.ClosedCount++
		}
	}
	return value
}

type sidebarInteractionIntent struct {
	foreground    bool
	page          *page
	owner         *session
	workspace     *workspaceRuntime
	store         *sessionstate.Store
	guard         commandKernelGuard
	projection    string
	before, after commandKernelTarget
	plan          sidebarstate.Plan
	rows          []sideRow
	filtered      bool
}

func (a *App) resolveSidebarInteraction(id string, args uiCommandArgs) (*sidebarInteractionIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if a.workspaceModalOpen() {
		return nil, fmt.Errorf("请先关闭当前面板")
	}
	var s *session
	var target *page
	if id == "sidebar.navigate" {
		s = a.current()
		if s == nil || s.current() == nil || args.Page != "" && args.Page != s.current().id || args.Repository != "" && !a.catalogSessionMatches(s, args.Repository) {
			return nil, fmt.Errorf("侧栏仓库已变化，请重新选择")
		}
	} else if id == "tree.expand" && args.Tree == "sidebar" {
		var err error
		s, target, err = a.commandOwnerPage(args, func(p *page) bool { return p != nil })
		if err != nil {
			return nil, err
		}
		if len(args.TreeChanges) > 0 || args.Expanded == nil || args.Recursive != nil && *args.Recursive || args.Mode != "" && (args.Mode != "all" || args.Target != "") {
			return nil, fmt.Errorf("侧栏目录不支持此范围")
		}
	} else {
		return nil, fmt.Errorf("缺少正式侧栏状态合同")
	}
	owner := s
	if target == nil {
		target = s.current()
	}
	context := sidebarContext(s, target)
	s = &context
	if s.commandEpoch == 0 {
		return nil, fmt.Errorf("缺少正式侧栏仓库身份")
	}
	if s.repo == nil || s.unavailable != nil {
		return nil, fmt.Errorf("仓库暂不可用，请重试")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.sidebarPageToken(owner, target) {
		return nil, fmt.Errorf("侧栏视图已变化，请重新查询")
	}
	if a.resume == nil || a.resume.blocked || a.resume.store == nil {
		return nil, fmt.Errorf("会话状态存储不可用，侧栏状态已保留")
	}
	rows, view := a.sidebarRowsSnapshot(s)
	cursor := s.current().sideCursorKey
	if i := sidebarCursorIndex(rows, cursor); i >= 0 {
		cursor = sidebarRowKey(rows[i])
	}
	snapshot := sidebarstate.Snapshot{Cursor: cursor, Closed: view.active()}
	for _, row := range rows {
		snapshot.Rows = append(snapshot.Rows, sidebarstate.Row{Key: sidebarRowKey(row), Target: row.Target, Container: row.Header || row.Folder})
	}
	request := sidebarstate.Request{Direction: args.Direction, Target: args.Target}
	if id == "tree.expand" {
		request.Direction, request.Expanded = "expand", *args.Expanded
		if args.Target == "" {
			request.Direction, request.All = "", true
			snapshot.Containers = a.sidebarContainerRows(s, rows, view)
		}
	}
	plan, err := sidebarstate.Prepare(snapshot, request)
	if err != nil {
		return nil, err
	}
	plan.CursorChanged = plan.CursorChanged || plan.Cursor != s.current().sideCursorKey
	// Rebuild the accepted projection without lending the candidate maps to the
	// model. A collapse can hide the previous cursor; remap exactly as restore.
	candidate := detachedSidebarContext(s)
	candidate.current().collapsed, candidate.current().filterCollapsed = maps.Clone(view.collapsed), maps.Clone(view.filterCollapsed)
	if plan.ExpansionChanged {
		if view.filtered {
			candidate.current().filterCollapsed = maps.Clone(plan.Closed)
		} else {
			candidate.current().collapsed = maps.Clone(plan.Closed)
		}
	}
	nextRows, _ := a.sidebarRowsSnapshot(&candidate)
	if plan.Cursor != "" {
		plan.Index = slices.IndexFunc(nextRows, func(row sideRow) bool { return sidebarRowKey(row) == plan.Cursor })
		if plan.Index < 0 {
			if len(nextRows) > 0 {
				plan.Index = 0
				plan.Cursor = sidebarRowKey(nextRows[0])
			} else {
				plan.Cursor = ""
			}
		}
	}
	plan.CursorChanged = plan.Cursor != s.current().sideCursorKey
	v := &sidebarInteractionIntent{foreground: id == "sidebar.navigate", page: target, owner: owner, workspace: a.resume, store: a.resume.store, guard: a.liveOpenPageGuard(owner, target), plan: plan, rows: nextRows, filtered: view.filtered}
	v.projection = a.sidebarPageToken(owner, target)
	v.before = commandKernelTarget{Owner: v.guard.Owner, Reference: args.Target, SidebarInteraction: sidebarInteractionValue(s.current().sideCursorKey, rows, view.active(), view.filtered)}
	v.after = commandKernelTarget{Owner: v.guard.Owner, Reference: args.Target, SidebarInteraction: sidebarInteractionValue(plan.Cursor, nextRows, plan.Closed, view.filtered)}
	return v, nil
}
func (a *App) sidebarInteractionGuard(v *sidebarInteractionIntent) commandKernelGuard {
	if v == nil || v.owner == nil || v.page == nil || v.foreground && (a.current() != v.owner || v.owner.current() != v.page) || a.closing || a.resume != v.workspace || a.resume.store != v.store || a.resume.blocked || v.owner.unavailable != nil || !a.sessions.Contains(v.owner) || a.sidebarPageToken(v.owner, v.page) != v.projection {
		return commandKernelGuard{}
	}
	return a.liveOpenPageGuard(v.owner, v.page)
}
func (a *App) newSidebarInteractionExecution(result UICommandResult, v *sidebarInteractionIntent) (*uiCommandExecution, error) {
	k, err := startCommandKernel(context.Background(), commandKernelStart{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: v.guard, Target: v.after})
	if err != nil {
		return nil, err
	}
	e := &uiCommandExecution{result: result, kernel: k, sidebar: v}
	k.onTerminal = func() {
		v.owner, v.workspace, v.store = nil, nil, nil
		v.page = nil
		v.rows = nil
		v.plan = sidebarstate.Plan{}
		v.before, v.after = commandKernelTarget{}, commandKernelTarget{}
	}
	return e, nil
}
func (a *App) applySidebarInteraction(e *uiCommandExecution) error {
	v := e.sidebar
	if v == nil || a.commands.active != e || !v.guard.matches(a.sidebarInteractionGuard(v)) {
		return fmt.Errorf("侧栏目标已变化，请重新选择")
	}
	facts := []commandKernelEffect{}
	if v.plan.CursorChanged {
		facts = append(facts, commandKernelEffect{Kind: "sidebar.cursor.applied", Before: v.before, After: v.after})
	}
	if v.plan.ExpansionChanged {
		facts = append(facts, commandKernelEffect{Kind: "sidebar.expansion.applied", Before: v.before, After: v.after})
	}
	if len(facts) == 0 {
		if a.current() == v.owner && v.owner.current() == v.page {
			a.cancelKeyboardTransfer()
		}
		return nil
	}
	if err := e.kernel.commit(a.sidebarInteractionGuard(v), facts, func() UIStateToken {
		if a.current() == v.owner && v.owner.current() == v.page {
			a.cancelKeyboardTransfer()
		}
		if v.plan.ExpansionChanged {
			if v.filtered {
				v.page.filterCollapsed = maps.Clone(v.plan.Closed)
			} else {
				v.page.collapsed = maps.Clone(v.plan.Closed)
			}
		}
		v.page.sidebarRows = slices.Clone(v.rows)
		v.page.sideCursor, v.page.sideCursorKey = v.plan.Index, v.plan.Cursor
		if v.plan.CursorChanged && v.plan.Index >= 0 {
			v.page.sideRevealSerial++
			v.page.sideRevealIndex = v.plan.Index
		}
		return a.uiStateToken()
	}); err != nil {
		return err
	}
	if err := a.checkpoint(true); err != nil {
		e.fail("sidebar_save_failed", err.Error())
		return err
	}
	return nil
}

func sidebarEffectiveCursor(rows []sideRow, requested string) string {
	if index := sidebarCursorIndex(rows, requested); index >= 0 {
		return sidebarRowKey(rows[index])
	}
	return ""
}
