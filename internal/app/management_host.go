package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationui"
	"xggit/internal/connectionui"
	"xggit/internal/managementui"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
	"xggit/internal/settingsui"

	"github.com/egoist/mygo/ui"
)

// The choice is runtime-only. Workspace restore still owns the catalog's
// saved visibility and both feature domains retain their own drafts.
func (a *App) managementDestination() string {
	switch a.managementSection {
	case "catalog":
		if a.catalog.panel.Open {
			return "catalog"
		}
	case "settings", "drafts", "grants":
		if a.settings {
			return a.managementSection
		}
	default:
		if a.catalog.panel.Open {
			return "catalog"
		}
		if a.settings {
			return "settings"
		}
	}
	return ""
}

func (a *App) closeManagement(source string) error {
	if a.catalog.panel.Open {
		if result := a.invokeCommand("catalog.open", source, cmdexec.Args{Visible: cmdexec.Bool(false)}); result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	if a.settings {
		if result := a.invokeCommand("panel.close", source, cmdexec.Args{Panel: "settings"}); result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	return nil
}

type managementDraftRestore struct {
	request string
	draft   collaboration.Draft
}

func (a *App) managementView(c *ui.Context) {
	a.settleManagementDraftRestore()
	section := a.managementDestination()
	if section == "" {
		return
	}
	m := managementui.Model{NoDraftHover: a.prefs.noListHover("drafts"), Section: section, Problem: a.managementError, RestoreBusy: a.managementRestore != nil, Labels: managementui.Labels{
		Excluded: a.tr("已排除"), Access: a.tr("CLI 权限"), Scope: a.tr("仓库范围"), Close: a.tr("关闭"), Settings: a.tr("设置"), Catalog: a.tr("仓库管理"),
		Drafts: a.tr("草稿"), Grants: a.tr("AI 授权"), Restore: a.tr("恢复草稿"), NoDrafts: a.tr("暂无草稿"),
		Client: a.tr("客户端名称"), Create: a.tr("创建授权"), Active: a.tr("有效"),
		NoGrants: a.tr("暂无客户端"), GrantHint: a.tr("新客户端默认不关联仓库，CLI 权限为共读。创建后可调整范围和权限。"), Credential: a.tr("新授权凭据"),
		AllRepos: a.tr("全部仓库"), Discard: a.tr("丢弃"), Cancel: a.tr("取消"), ConfirmDiscard: a.tr("确认丢弃草稿"), DraftPrompt: a.tr("丢弃这份未发布草稿？"),
		SelectedScope: a.tr("仅所选仓库"), AllScope: a.tr("所有仓库"), Future: a.tr("包含未来打开的仓库。取消勾选可单独排除。"),
		SaveScope: a.tr("保存范围"), ConfirmScope: a.tr("确认按勾选的仓库更新访问范围？"), ConfirmAll: a.tr("确认授权所有仓库，包括未来打开的仓库？未勾选的仓库除外。"),
		Enable: a.tr("启用"), Disable: a.tr("停用"), Disabled: a.tr("已停用"), Delete: a.tr("删除客户端"),
		DeletePrompt: a.tr("删除后原密钥立即失效："), ConfirmDelete: a.tr("确认删除客户端"),
		CLINone: a.tr("未启用 CLI"), CLIRead: a.tr("共读"), CLICollaborate: a.tr("协作"),
	}}
	var settings settingsFrame
	var catalog connectionFrame
	var collaborationState collaboration.State
	switch section {
	case "settings":
		if a.settingsUI == nil {
			a.settingsUI = settingsui.New()
		}
		settings = a.settingsProjection(c)
		m.Settings = settings.model
	case "catalog":
		if a.connectionUI == nil {
			a.connectionUI = connectionui.New()
		}
		catalog = a.connectionProjection(c, "catalog")
		m.Catalog = catalog.model
	case "drafts", "grants":
		collaborationState = a.projectManagementCollaboration(&m)
	}
	report := managementui.Render(c, m, a.settingsUI, a.connectionUI)
	var err error
	switch section {
	case "settings":
		a.settingsReadingScene = settings.model.Values().Scene
		err = a.consumeSettingsReport(settings, report.Settings)
	case "catalog":
		a.catalog.readingScene = catalog.model.Values().Scene
		err = a.consumeConnectionReport(catalog, report.Catalog)
	}
	if err == nil {
		err = a.consumeManagementReport(section, collaborationState, report)
	}
	if section == "catalog" && len(report.Catalog.Actions) > 0 && (err == nil || err.Error() == a.catalogInteractionError()) {
		// Catalog failures already have one target-bound message above the list.
		a.managementError = ""
	} else if err != nil {
		a.managementError = err.Error()
	} else if report.Close || report.Escape || report.Section != "" || report.Draft != "" || report.CreateGrant != "" || report.SelectRepository || report.Discard != "" || report.Client != "" || report.ClientAction != "" {
		a.managementError = ""
	}
}

func (a *App) consumeManagementReport(section string, state collaboration.State, r managementui.Report) error {
	if r.Close || r.Escape || a.managementDestination() == "" {
		source := "button"
		if r.Escape {
			source = "internal"
		}
		a.managementRestore = nil
		return a.closeManagement(source)
	}
	if r.Section != "" {
		a.managementRestore = nil
		id, args := "settings.open", cmdexec.Args{Target: r.Section}
		if r.Section == "catalog" {
			id, args = "catalog.open", cmdexec.Args{}
		}
		return managementCommandError(a.invokeCommand(id, "button", args))
	}
	if section != a.managementDestination() {
		return nil
	}
	if section == "drafts" {
		if r.SelectRepository {
			a.managementRestore = nil
			return managementCommandError(a.submitCollaboration("collaboration.management", collaboration.Request{Kind: "drafts", Target: r.Repository}))
		}
		id := r.Draft
		if r.Discard != "" {
			id = r.Discard
		}
		if id == "" {
			return nil
		}
		draft, ok := state.Drafts[id]
		if !ok {
			return fmt.Errorf("草稿不存在")
		}
		if r.Discard != "" {
			return managementCommandError(a.submitCollaboration("collaboration.draft.discard", collaboration.Request{Kind: "management", Repository: draft.Space, DraftID: draft.ID, ExpectedRevision: uint64(draft.Updated)}))
		}
		return a.beginManagementDraftRestore(draft)
	}
	if section == "grants" {
		if r.Client != "" {
			return managementCommandError(a.submitCollaboration("collaboration.management", collaboration.Request{Kind: "grants", Target: r.Client}))
		}
		if r.CreateGrant != "" {
			return managementCommandError(a.submitCollaboration("collaboration.client", collaboration.Request{Kind: "create", Title: r.CreateGrant}))
		}
		if r.ClientAction != "" {
			client := a.visibleManagementClient(state)
			g, ok := state.Grants[client]
			if !ok || g.Revoked {
				return fmt.Errorf("客户端已变化")
			}
			return managementCommandError(a.submitCollaboration("collaboration.client", collaboration.Request{Kind: r.ClientAction, Target: client, Status: r.Mode, Body: r.Scope, Source: r.CLIAccess, ExpectedRevision: g.Revision}))
		}
	}
	return nil
}

func managementCommandError(result cmdexec.Result) error {
	if result.Error != nil {
		return fmt.Errorf("%s", result.Error.Message)
	}
	return nil
}

func (a *App) managementRepoFilter() string {
	if a.managementDraftSpaceSet {
		return a.managementDraftSpace
	}
	if s := a.current(); s != nil {
		return a.collaborationSpace(s)
	}
	return ""
}

func (a *App) visibleManagementClient(state collaboration.State) string {
	if g, ok := state.Grants[a.managementClientID]; ok && !g.Revoked {
		return g.ID
	}
	first := ""
	for id, g := range state.Grants {
		if !g.Revoked && (first == "" || id < first) {
			first = id
		}
	}
	return first
}

func (a *App) projectManagementCollaboration(m *managementui.Model) collaboration.State {
	if a.collaboration.store == nil || a.catalog.store == nil {
		m.Message = a.tr("协作存储不可用")
		return collaboration.State{}
	}
	catalog := a.catalog.store.Snapshot()
	m.OwnerKey = strconv.FormatUint(a.settingsSession, 10)
	state := a.collaboration.store.Management()
	for _, entry := range catalog.Entries {
		source, ok := entry.Sources[entry.DefaultSourceID]
		if !ok {
			continue
		}
		location := catalogSourceLocation(catalog, source)
		m.Repositories = append(m.Repositories, managementui.RepositoryRow{ID: entry.ID, Name: entry.Name, Location: location})
	}
	slices.SortFunc(m.Repositories, func(a, b managementui.RepositoryRow) int {
		if cmp := strings.Compare(a.Name, b.Name); cmp != 0 {
			return cmp
		}
		if cmp := strings.Compare(a.Location, b.Location); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.ID, b.ID)
	})
	if m.Section == "drafts" {
		for id, d := range a.collaboration.pending {
			state.Drafts[id] = d
		}
		m.RepoFilter = a.managementRepoFilter()
		if m.RepoFilter != "" {
			m.Labels.NoDrafts = a.tr("当前仓库暂无草稿")
		}
		m.Drafts = a.managementDraftRows(state.Drafts, catalog, m.RepoFilter)
	} else {
		m.SelectedClient = a.visibleManagementClient(state)
		for _, grant := range state.Grants {
			if grant.Revoked {
				continue
			}
			access := grant.CLIAccess
			if !collaboration.ValidCLIAccess(access) {
				access = "none"
			}
			mode, repos := grant.ScopeMode, grant.Scope
			if mode == "" {
				mode, repos = "selected", grant.Space
			}
			m.Grants = append(m.Grants, managementui.GrantRow{ID: grant.ID, Name: grant.Name, Mode: mode, CLIAccess: access, Repositories: repos, Version: strconv.FormatUint(grant.Revision, 10), Disabled: grant.Disabled})
		}
		slices.SortFunc(m.Grants, func(a, b managementui.GrantRow) int {
			if cmp := strings.Compare(a.Name, b.Name); cmp != 0 {
				return cmp
			}
			return strings.Compare(a.ID, b.ID)
		})
		if a.collaboration.secretClient == m.SelectedClient {
			m.Secret = a.collaboration.secret
		}
	}
	// Native menus are rebuilt when chosen. Bind the visible order and current target.
	m.MenuToken = cmdkernel.Key([]any{m.OwnerKey, m.Section, m.RepoFilter, m.Repositories, m.SelectedClient, m.Grants})
	return state
}

func (a *App) managementDraftRows(drafts map[string]collaboration.Draft, catalog repocatalog.Catalog, filter string) []managementui.DraftRow {
	items := make([]collaboration.Draft, 0, len(drafts))
	for _, d := range drafts {
		if filter == "" || d.Space == filter {
			items = append(items, d)
		}
	}
	slices.SortFunc(items, func(a, b collaboration.Draft) int {
		if a.Updated > b.Updated {
			return -1
		}
		if a.Updated < b.Updated {
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	origins := make(map[string]string)
	for _, s := range a.sessions.All() {
		space := a.collaborationSpace(s)
		for _, p := range s.pages.All() {
			origins[space+"\x00"+p.id] = p.title
		}
	}
	rows := make([]managementui.DraftRow, 0, len(items))
	for _, d := range items {
		origin := origins[d.Space+"\x00"+d.Page]
		if origin == "" {
			origin = a.tr("页面已关闭")
		}
		entry := catalog.Entries[d.Space]
		repo, location := entry.Name, entry.Name
		if repo == "" {
			repo, location = d.Space, d.Space
		}
		if source, ok := entry.Sources[entry.DefaultSourceID]; ok {
			location += " · " + catalogSourceLocation(catalog, source)
		}
		target := d.Anchor.Path
		if d.Anchor.Line > 0 && target != "" {
			target += fmt.Sprintf(":%d", d.Anchor.Line)
		}
		if d.Anchor.OID != "" {
			if target != "" {
				target += " · "
			}
			target += a.short(d.Anchor.OID)
		}
		if target == "" {
			target = a.tr(collaborationui.DraftLabel(d))
		}
		rows = append(rows, managementui.DraftRow{ID: d.ID, Target: target, Origin: origin, RepoName: repo, RepoLocation: location,
			Title: strings.TrimSpace(d.Title), Body: strings.TrimSpace(d.Body), Preview: strings.TrimSpace(d.Title + " " + d.Body), Updated: time.UnixMilli(d.Updated).Format("01-02 15:04"), Version: strconv.FormatInt(d.Updated, 10)})
	}
	return rows
}

func (a *App) beginManagementDraftRestore(d collaboration.Draft) error {
	if a.managementRestore != nil {
		return fmt.Errorf("正在恢复草稿")
	}
	if current := a.current(); current != nil && d.Space == a.collaborationSpace(current) && current.unavailable == nil {
		return a.restoreManagementDraft(current, d)
	}
	result := a.invokeCommand("catalog.activate", "button", cmdexec.Args{Repository: d.Space})
	if err := managementCommandError(result); err != nil {
		return err
	}
	a.managementRestore = &managementDraftRestore{request: result.RequestID, draft: d}
	a.settleManagementDraftRestore()
	return nil
}

func (a *App) settleManagementDraftRestore() {
	pending := a.managementRestore
	if pending == nil {
		return
	}
	if a.managementDestination() != "drafts" {
		a.managementRestore = nil
		return
	}
	result, ok := a.UICommandResult(pending.request)
	if ok && (result.Status == "pending" || result.Status == "running" || result.Status == "accepted") {
		return
	}
	a.managementRestore = nil
	if !ok || result.Status != "completed" {
		if err := managementCommandError(result); err != nil {
			a.managementError = err.Error()
		} else {
			a.managementError = "仓库未能打开，草稿仍在"
		}
		return
	}
	current := a.current()
	if current == nil || current.unavailable != nil || a.collaborationSpace(current) != pending.draft.Space {
		a.managementError = "当前仓库已变化，未恢复草稿"
		return
	}
	d, exists := a.collaboration.store.Management().Drafts[pending.draft.ID]
	if pendingDraft, ok := a.collaboration.pending[pending.draft.ID]; ok {
		d, exists = pendingDraft, true
	}
	if !exists || d != pending.draft {
		a.managementError = "草稿已变化，请重新确认"
		return
	}
	if err := a.restoreManagementDraft(current, d); err != nil {
		a.managementError = err.Error()
	}
}

func (a *App) restoreManagementDraft(s *session, d collaboration.Draft) error {
	if a.current() != s || s.current() == nil || d.Space != a.collaborationSpace(s) {
		return fmt.Errorf("草稿所属仓库已变化")
	}
	p := s.current()
	state := a.collaboration.snapshot()
	anchor, _, err := collaborationDraftTarget(state, d)
	if err != nil {
		return err
	}
	onOriginal := p.id == d.Page && sameCollaborationAnchor(anchor, collaborationAnchor(p))
	if !onOriginal && p.kind != pagekind.Todo {
		result := a.invokeCommand("todo.open", "button", a.pageCommandArguments(s, p))
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		p = s.current()
		if p == nil || p.kind != pagekind.Todo {
			return fmt.Errorf("未能打开草稿恢复页面")
		}
	}
	result := a.submitCollaboration("collaboration.view", collaboration.Request{Repository: a.repositoryCommandKey(s), Page: p.id, Kind: "resume", Target: d.ID})
	if result.Error != nil {
		return fmt.Errorf("%s", result.Error.Message)
	}
	return a.closeManagement("button")
}
