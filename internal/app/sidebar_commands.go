package app

// Cross-feature coordination. A prepared interaction stays bound to one workspace,
// repository, page, projection and storage generation. Only detached row and expansion values
// leave the projection builder. In particular, its temporary session copy is never returned
// to a UI caller.

import (
	"fmt"
	"maps"
	"slices"
	"xggit/internal/feature"
	"xggit/internal/feature/sidebar"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/sessionstate"
)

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
func (a *App) cachedSidebarRows(s *session, refs *sessionReferences) sidebarRowsProjection {
	if s == nil || s.current() == nil {
		return sidebarRowsProjection{}
	}
	if refs == nil {
		refs = s.referenceLookup()
	}
	// sidebarAllows also depends on whether this page follows the whole
	// reference set, a selection or a fixed revision.
	var scope any
	switch s.current().sidebar.Scope() {
	case "仅引用":
		scope = s.current().membership.Visible()
	case "选定引用":
		if s.current().dynamicReferences() {
			scope = s.current().timeline.ReferenceMode()
		}
	}
	key := cmdkernel.Key([]any{refs.token, s.current().repo.Path, s.current().repo.Head, s.current().repo.Branch, s.current().repo.Capability(gitread.CapWorkingTree).Available,
		s.current().sidebar.WithCursor(""), // a move of the cursor keeps the rows
		s.current().timeline.Included(), s.current().timeline.Hidden(), scope, a.prefs.Stars[s.repo.Identity()], a.prefs.Recent[s.repo.Identity()],
		s.stashes, s.modules, a.prefs.HashLength})
	if cached := s.current().sidebarRowsProjection; cached.key == key {
		return cached
	}
	view := detachedSidebarContext(s)
	rows := a.buildSidebarRows(&view, a.sortedRefs(s))
	s.current().sidebarRowsProjection = sidebarRowsProjection{key: key, rows: rows, labelFocus: sidebar.BranchLabelFocus(rows, s.current().sidebar.Filter()), view: sidebarRowsView{collapsed: view.current().sidebar.Collapsed(), filterCollapsed: view.current().sidebar.FilterCollapsed(), filtered: s.current().sidebar.Filter() != ""}}
	return s.current().sidebarRowsProjection
}
func (a *App) sidebarContainerRows(s *session, rows []sideRow, view sidebarRowsView) []sideRow {
	expanded := detachedSidebarContext(s)
	expanded.current().sidebar = expanded.current().sidebar.OpeningAll(rows, view.collapsed)
	return a.buildSidebarRows(&expanded, a.sortedRefs(s))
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
	return cmdkernel.Key([]any{a.commands.run, s.commandEpoch, fmt.Sprintf("%p:%p", s, p), p.commandInstance, p.repo.Identity(), p.repo.Path, p.repo.Head, rowsKey, p.sidebar.Cursor()})
}
func (a *App) sidebarPageToken(s *session, p *page) string {
	if s == nil || p == nil {
		return ""
	}
	context := sidebarContext(s, p)
	return a.sidebarPageTokenForRows(s, p, a.cachedSidebarRows(&context, nil).key)
}

type sidebarInteractionIntent struct {
	foreground    bool
	page          *page
	owner         *session
	workspace     *workspaceRuntime
	store         *sessionstate.Store
	guard         cmdkernel.Guard
	projection    string
	before, after cmdkernel.Target
	plan          sidebar.Interaction
}

func sidebarOf(e *cmdexec.Execution) *sidebarInteractionIntent {
	return cmdexec.ValueOf[sidebarInteractionIntent](e)
}

func (a *App) resolveSidebarInteraction(s *session, target *page, foreground bool, direction, key, token string, expanded *bool) (*sidebarInteractionIntent, error) {
	owner := s
	if target == nil {
		target = s.current()
	}
	context := sidebarContext(s, target)
	s = &context
	if s.commandEpoch == 0 {
		return nil, fmt.Errorf("缺少正式侧栏仓库身份")
	}
	if s.repo == nil || s.unavailable.Present() {
		return nil, fmt.Errorf("仓库暂不可用，请重试")
	}
	if token != "" && token != a.sidebarPageToken(owner, target) {
		return nil, fmt.Errorf("侧栏视图已变化，请重新查询")
	}
	if a.resume == nil || a.resume.blocked || a.resume.store == nil {
		return nil, fmt.Errorf("会话状态存储不可用，侧栏状态已保留")
	}
	rows, view := a.sidebarRowsSnapshot(s)
	projected := s.current().sidebar.WithCollapsed(view.collapsed).WithFilterCollapsed(view.filterCollapsed)
	var containers []sideRow
	if expanded != nil && key == "" {
		containers = a.sidebarContainerRows(s, rows, view)
	}
	plan, err := projected.Prepare(direction, key, expanded, rows, containers, func(next sidebar.State) []sideRow {
		candidate := detachedSidebarContext(s)
		candidate.current().sidebar = next
		nextRows, _ := a.sidebarRowsSnapshot(&candidate)
		return nextRows
	})
	if err != nil {
		return nil, err
	}
	v := &sidebarInteractionIntent{foreground: foreground, page: target, owner: owner, workspace: a.resume, store: a.resume.store, guard: a.liveOpenPageGuard(owner, target), plan: plan}
	v.projection = a.sidebarPageToken(owner, target)
	v.before, v.after = plan.Targets(v.guard.Owner, key)
	return v, nil
}
func (a *App) sidebarInteractionGuard(v *sidebarInteractionIntent) cmdkernel.Guard {
	if v == nil || v.owner == nil || v.page == nil || v.foreground && (a.current() != v.owner || v.owner.current() != v.page) || a.closing || a.resume != v.workspace || a.resume.store != v.store || a.resume.blocked || v.owner.unavailable.Present() || !a.sessions.Contains(v.owner) || a.sidebarPageToken(v.owner, v.page) != v.projection {
		return cmdkernel.Guard{}
	}
	return a.liveOpenPageGuard(v.owner, v.page)
}
func (a *App) beginSidebarInteraction(v *sidebarInteractionIntent) (feature.Start, error) {
	return feature.Start{Guard: v.guard, Target: v.after, Release: func() { *v = sidebarInteractionIntent{} }}, nil
}
func (a *App) applySidebarInteraction(e *cmdexec.Execution) error {
	v := sidebarOf(e)
	if v == nil || a.commands.active != e || !v.guard.Matches(a.sidebarInteractionGuard(v)) {
		return fmt.Errorf("侧栏目标已变化，请重新选择")
	}
	facts := v.plan.Effects(v.before, v.after)
	if len(facts) == 0 {
		if a.current() == v.owner && v.owner.current() == v.page {
			a.cancelKeyboardTransfer()
		}
		return nil
	}
	if err := e.Kernel.Commit(a.sidebarInteractionGuard(v), facts, func() cmdkernel.StateToken {
		if a.current() == v.owner && v.owner.current() == v.page {
			a.cancelKeyboardTransfer()
		}
		v.page.sidebar, v.page.sideReading, v.page.sidebarRows = v.plan.Install(v.page.sidebar, v.page.sideReading)
		return a.uiStateToken()
	}); err != nil {
		return err
	}
	if err := a.checkpoint(true); err != nil {
		e.Fail("sidebar_save_failed", err.Error())
		return err
	}
	return nil
}

func sidebarEffectiveCursor(rows []sideRow, key string) string {
	return sidebar.EffectiveCursor(rows, key)
}
func sidebarCursorIndex(rows []sideRow, key string) int { return sidebar.CursorIndex(rows, key) }
func sidebarRowKey(row sideRow) string                  { return sidebar.RowKey(row) }
func sidebarKeyMatches(row sideRow, key string) bool    { return sidebar.KeyMatches(row, key) }
func (a *App) validateSidebarNavigation(args sidebar.Navigate) error {
	if a.workspaceModalOpen() {
		return fmt.Errorf("请先关闭当前面板")
	}
	s := a.current()
	if a.closing || s == nil || s.current() == nil || args.Page != "" && args.Page != s.current().ID() || s.commandEpoch == 0 || s.repo == nil || s.unavailable.Present() || args.Repository != "" && !a.catalogSessionMatches(s, args.Repository) {
		return fmt.Errorf("侧栏仓库已变化，请重新选择")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.sidebarProjectionToken(s) {
		return fmt.Errorf("侧栏视图已变化，请重新查询")
	}
	rows, _ := a.sidebarRowsSnapshot(s)
	return (sidebar.Navigate{Direction: args.Direction, Target: args.Target}).Validate(rows, s.current().sidebar.Cursor(), a.win != nil || a.uiPost != nil)
}

func (a *App) coordinateSidebar(v *sidebarInteractionIntent, err error) (feature.Intent[sidebar.Host], error) {
	if err != nil {
		return nil, err
	}
	return linkSidebar[sidebar.Host](a, v), nil
}
