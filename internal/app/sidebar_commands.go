package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/sessionstate"
	"xggit/internal/sidebarstate"
)

type sidebarInteractionSummary struct {
	Cursor       string `json:"cursor"`
	Filtered     bool   `json:"filtered"`
	VisibleRows  int    `json:"visibleRows"`
	ClosedCount  int    `json:"closedCount"`
	ExpansionKey string `json:"expansionKey"`
}

var sidebarInteractionFact = cmdkernel.NewFact[sidebarInteractionSummary](30, "sidebarInteraction")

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
		scope = s.current().scopeRefs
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
	s.current().sidebarRowsProjection = sidebarRowsProjection{key: key, rows: rows, labelFocus: branchLabelFocus(rows, s.current().sidebar.Filter()), view: sidebarRowsView{collapsed: view.current().sidebar.Collapsed(), filterCollapsed: view.current().sidebar.FilterCollapsed(), filtered: s.current().sidebar.Filter() != ""}}
	return s.current().sidebarRowsProjection
}
func (a *App) sidebarContainerRows(s *session, rows []sideRow, view sidebarRowsView) []sidebarstate.Row {
	open := map[string]bool{}
	for key := range view.collapsed {
		open[key] = false
	}
	for _, row := range rows {
		if row.Header {
			open[row.Target] = false
		}
	}
	expanded := detachedSidebarContext(s)
	expanded.current().sidebar = expanded.current().sidebar.WithCollapsed(open).WithFilterCollapsed(nil)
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
	return cmdkernel.Key([]any{a.commands.run, s.commandEpoch, fmt.Sprintf("%p:%p", s, p), p.commandInstance, p.repo.Identity(), p.repo.Path, p.repo.Head, rowsKey, p.sidebar.Cursor()})
}
func (a *App) sidebarPageToken(s *session, p *page) string {
	if s == nil || p == nil {
		return ""
	}
	context := sidebarContext(s, p)
	return a.sidebarPageTokenForRows(s, p, a.cachedSidebarRows(&context, nil).key)
}

func sidebarInteractionValue(cursor string, rows []sideRow, closed map[string]bool, filtered bool) *sidebarInteractionSummary {
	value := &sidebarInteractionSummary{Cursor: cursor, Filtered: filtered, VisibleRows: len(rows), ExpansionKey: cmdkernel.Key(closed)}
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
	guard         cmdkernel.Guard
	projection    string
	before, after cmdkernel.Target
	plan          sidebarstate.Plan
	rows          []sideRow
	filtered      bool
}

func sidebarOf(e *cmdexec.Execution) *sidebarInteractionIntent {
	return cmdexec.ValueOf[sidebarInteractionIntent](e)
}

func (a *App) resolveSidebarInteraction(id string, args cmdexec.Args) (*sidebarInteractionIntent, error) {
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
	cursor := s.current().sidebar.Cursor()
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
	plan.CursorChanged = plan.CursorChanged || plan.Cursor != s.current().sidebar.Cursor()
	// Rebuild the accepted projection without lending the candidate maps to the
	// model. A collapse can hide the previous cursor; remap exactly as restore.
	candidate := detachedSidebarContext(s)
	candidate.current().sidebar = candidate.current().sidebar.WithCollapsed(view.collapsed).WithFilterCollapsed(view.filterCollapsed)
	if plan.ExpansionChanged {
		if view.filtered {
			candidate.current().sidebar = candidate.current().sidebar.WithFilterCollapsed(plan.Closed)
		} else {
			candidate.current().sidebar = candidate.current().sidebar.WithCollapsed(plan.Closed)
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
	plan.CursorChanged = plan.Cursor != s.current().sidebar.Cursor()
	v := &sidebarInteractionIntent{foreground: id == "sidebar.navigate", page: target, owner: owner, workspace: a.resume, store: a.resume.store, guard: a.liveOpenPageGuard(owner, target), plan: plan, rows: nextRows, filtered: view.filtered}
	v.projection = a.sidebarPageToken(owner, target)
	v.before = cmdkernel.Target{Owner: v.guard.Owner, Reference: args.Target, Facts: cmdkernel.Facts{sidebarInteractionFact.Of(sidebarInteractionValue(s.current().sidebar.Cursor(), rows, view.active(), view.filtered))}}
	v.after = cmdkernel.Target{Owner: v.guard.Owner, Reference: args.Target, Facts: cmdkernel.Facts{sidebarInteractionFact.Of(sidebarInteractionValue(plan.Cursor, nextRows, plan.Closed, view.filtered))}}
	return v, nil
}
func (a *App) sidebarInteractionGuard(v *sidebarInteractionIntent) cmdkernel.Guard {
	if v == nil || v.owner == nil || v.page == nil || v.foreground && (a.current() != v.owner || v.owner.current() != v.page) || a.closing || a.resume != v.workspace || a.resume.store != v.store || a.resume.blocked || v.owner.unavailable != nil || !a.sessions.Contains(v.owner) || a.sidebarPageToken(v.owner, v.page) != v.projection {
		return cmdkernel.Guard{}
	}
	return a.liveOpenPageGuard(v.owner, v.page)
}
func (a *App) newSidebarInteractionExecution(result cmdexec.Result, v *sidebarInteractionIntent) (*cmdexec.Execution, error) {
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: v.guard, Target: v.after})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() {
		v.owner, v.workspace, v.store = nil, nil, nil
		v.page = nil
		v.rows = nil
		v.plan = sidebarstate.Plan{}
		v.before, v.after = cmdkernel.Target{}, cmdkernel.Target{}
	}
	return e, nil
}
func (a *App) applySidebarInteraction(e *cmdexec.Execution) error {
	v := sidebarOf(e)
	if v == nil || a.commands.active != e || !v.guard.Matches(a.sidebarInteractionGuard(v)) {
		return fmt.Errorf("侧栏目标已变化，请重新选择")
	}
	facts := []cmdkernel.Effect{}
	if v.plan.CursorChanged {
		facts = append(facts, cmdkernel.Effect{Kind: "sidebar.cursor.applied", Before: v.before, After: v.after})
	}
	if v.plan.ExpansionChanged {
		facts = append(facts, cmdkernel.Effect{Kind: "sidebar.expansion.applied", Before: v.before, After: v.after})
	}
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
		if v.plan.ExpansionChanged {
			if v.filtered {
				v.page.sidebar = v.page.sidebar.WithFilterCollapsed(v.plan.Closed)
			} else {
				v.page.sidebar = v.page.sidebar.WithCollapsed(v.plan.Closed)
			}
		}
		v.page.sidebarRows = slices.Clone(v.rows)
		v.page.sideCursor = v.plan.Index
		v.page.sidebar = v.page.sidebar.WithCursor(v.plan.Cursor)
		if v.plan.CursorChanged && v.plan.Index >= 0 {
			v.page.sideRevealSerial++
			v.page.sideRevealIndex = v.plan.Index
		}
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

func sidebarEffectiveCursor(rows []sideRow, requested string) string {
	if index := sidebarCursorIndex(rows, requested); index >= 0 {
		return sidebarRowKey(rows[index])
	}
	return ""
}

func sidebarRowKey(r sideRow) string {
	return r.Group + ":" + r.Kind + ":" + r.Target + ":" + r.Path
}

// Compare the same key without formatting a temporary string per row.
// Match entire fields so names and paths containing colons remain valid.
func sidebarKeyMatches(r sideRow, key string) bool {
	if len(key) != len(r.Group)+len(r.Kind)+len(r.Target)+len(r.Path)+3 {
		return false
	}
	for _, field := range [...]string{r.Group, r.Kind, r.Target} {
		if !strings.HasPrefix(key, field) || key[len(field)] != ':' {
			return false
		}
		key = key[len(field)+1:]
	}
	return key == r.Path
}

func sidebarCursorIndex(rows []sideRow, key string) int {
	if key == "" || len(rows) == 0 {
		return -1
	}
	for i, row := range rows {
		if sidebarKeyMatches(row, key) {
			return i
		}
	}
	return 0
}

func (a *App) validateSidebarNavigation(args cmdexec.Args) error {
	if a.workspaceModalOpen() {
		return fmt.Errorf("请先关闭当前面板")
	}
	s := a.current()
	if a.closing || s == nil || s.current() == nil || args.Page != "" && args.Page != s.current().id || s.commandEpoch == 0 || s.repo == nil || s.unavailable != nil || args.Repository != "" && !a.catalogSessionMatches(s, args.Repository) {
		return fmt.Errorf("侧栏仓库已变化，请重新选择")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.sidebarProjectionToken(s) {
		return fmt.Errorf("侧栏视图已变化，请重新查询")
	}
	rows, _ := a.sidebarRowsSnapshot(s)
	key := args.Target
	if key == "" {
		if i := sidebarCursorIndex(rows, s.current().sidebar.Cursor()); i >= 0 {
			key = sidebarRowKey(rows[i])
		}
	}
	if args.Target == "" && (args.Direction == "next" || args.Direction == "previous") {
		return nil
	}
	for _, r := range rows {
		if sidebarRowKey(r) == key {
			if args.Direction == "activate" && !r.Header && !r.Folder && a.win == nil && a.uiPost == nil {
				return fmt.Errorf("此命令需要应用窗口")
			}
			return nil
		}
	}
	return fmt.Errorf("侧栏条目已不可见，请重新选择")
}
