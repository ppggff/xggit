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
	"xggit/internal/managementui"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

type managementDraftRestore struct {
	request string
	draft   collaboration.Draft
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
	if a.collaboration.store == nil || a.catalog.Store() == nil {
		m.Message = a.tr("协作存储不可用")
		return collaboration.State{}
	}
	catalog := a.catalog.Store().Snapshot()
	m.OwnerKey = strconv.FormatUint(a.settings.State.Session(), 10)
	state := a.collaboration.store.Management()
	for _, entry := range catalog.Entries {
		source, ok := entry.Sources[entry.DefaultSourceID]
		if !ok {
			continue
		}
		location := sourceaccess.Location(catalog, source)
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
			location += " · " + sourceaccess.Location(catalog, source)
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
