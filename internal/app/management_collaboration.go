package app

// Cross-feature coordination. Bind management and repository navigation.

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
	"xggit/internal/feature/discussion"
	"xggit/internal/managementui"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

func (a *App) managementRepoFilter() string {
	if space, ok := a.noteManager.Space(); ok {
		return space
	}
	if s := a.current(); s != nil {
		return a.collaborationSpace(s)
	}
	return ""
}

func (a *App) visibleManagementClient(state collaboration.State) string {
	return a.noteManager.VisibleClient(state)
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
		for id, d := range a.collaboration.local.Drafts() {
			state.Drafts[id] = d
		}
		m.RepoFilter = a.managementRepoFilter()
		if m.RepoFilter != "" {
			m.Labels.NoDrafts = a.tr("当前仓库暂无草稿")
		}
		m.Drafts = a.managementDraftRows(state.Drafts, catalog, m.RepoFilter)
	} else {
		m.SelectedClient = a.visibleManagementClient(state)
		for _, grant := range discussion.VisibleGrants(state) {
			m.Grants = append(m.Grants, managementui.GrantRow{ID: grant.ID, Name: grant.Name, Mode: grant.Mode, CLIAccess: grant.Permission, Repositories: grant.Repositories, Version: strconv.FormatUint(grant.Revision, 10), Disabled: grant.Disabled})
		}
		m.Secret = a.collaboration.local.DisplayedSecret(m.SelectedClient)
	}
	// Native menus are rebuilt when chosen. Bind the visible order and current target.
	m.MenuToken = cmdkernel.Key([]any{m.OwnerKey, m.Section, m.RepoFilter, m.Repositories, m.SelectedClient, m.Grants})
	return state
}

func (a *App) managementDraftRows(drafts map[string]collaboration.Draft, catalog repocatalog.Catalog, filter string) []managementui.DraftRow {
	items := discussion.OrderedDrafts(drafts, filter)
	origins := make(map[string]string)
	for _, s := range a.sessions.All() {
		space := a.collaborationSpace(s)
		for _, p := range s.pages.All() {
			origins[space+"\x00"+p.ID()] = p.Title()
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
	if a.noteManager.Opening() != nil {
		return fmt.Errorf("正在恢复草稿")
	}
	if current := a.current(); current != nil && d.Space == a.collaborationSpace(current) && !current.unavailable.Present() {
		return a.restoreManagementDraft(current, d)
	}
	result := a.invokeCommand("catalog.activate", "button", cmdexec.Address{Repository: d.Space})
	if err := managementCommandError(result); err != nil {
		return err
	}
	a.noteManager = a.noteManager.Waiting(result.RequestID, d)
	a.settleManagementDraftRestore()
	return nil
}

func (a *App) settleManagementDraftRestore() {
	pending := a.noteManager.Opening()
	if pending == nil {
		return
	}
	if a.managementDestination() != "drafts" {
		a.noteManager = a.noteManager.Cleared()
		return
	}
	result, ok := a.UICommandResult(pending.Request)
	if ok && (result.Status == "pending" || result.Status == "running" || result.Status == "accepted") {
		return
	}
	a.noteManager = a.noteManager.Cleared()
	if !ok || result.Status != "completed" {
		if err := managementCommandError(result); err != nil {
			a.managementRestoreFailed(err.Error())
		} else {
			a.managementRestoreFailed("仓库未能打开，草稿仍在")
		}
		return
	}
	current := a.current()
	if current == nil || current.unavailable.Present() || a.collaborationSpace(current) != pending.Draft.Space {
		a.managementRestoreFailed("当前仓库已变化，未恢复草稿")
		return
	}
	d, exists := pending.LiveDraft(a.collaboration.store.Management(), a.collaboration.local)
	if !exists {
		a.managementRestoreFailed("草稿已变化，请重新确认")
		return
	}
	if err := a.restoreManagementDraft(current, d); err != nil {
		a.managementRestoreFailed(err.Error())
	}
}

func (a *App) restoreManagementDraft(s *session, d collaboration.Draft) error {
	if a.current() != s || s.current() == nil || d.Space != a.collaborationSpace(s) {
		return fmt.Errorf("草稿所属仓库已变化")
	}
	p := s.current()
	state := a.collaboration.snapshot()
	anchor, _, err := discussion.DraftTarget(state, d)
	if err != nil {
		return err
	}
	onOriginal := p.ID() == d.Page && discussion.SameAnchor(anchor, collaborationAnchor(p))
	if !onOriginal && p.Kind() != pagekind.Todo {
		result := a.invokeCommand("todo.open", "button", a.pageCommandArguments(s, p))
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		p = s.current()
		if p == nil || p.Kind() != pagekind.Todo {
			return fmt.Errorf("未能打开草稿恢复页面")
		}
	}
	result := a.submitCollaboration("collaboration.view", collaboration.Request{Repository: a.repositoryCommandKey(s), Page: p.ID(), Kind: "resume", Target: d.ID})
	if result.Error != nil {
		return fmt.Errorf("%s", result.Error.Message)
	}
	return a.closeManagement("button")
}

func (a *App) clearDraftRestore() {
	a.noteManager = a.noteManager.Cleared()
}
