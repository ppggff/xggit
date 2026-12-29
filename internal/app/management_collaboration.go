package app

// Cross-feature coordination. Bind management and repository navigation.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
	"xggit/internal/managementui"
	"xggit/internal/pagekind"
)

func (a *App) managementRepoFilter() string {
	return a.noteManager.RepoFilter(func() string {
		if s := a.current(); s != nil {
			return a.collaborationSpace(s)
		}
		return ""
	})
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
	state := a.collaboration.store.Management()
	source := discussion.ManagementSource{
		Session: a.settings.State.Session(), Section: m.Section, Local: a.collaboration.local,
		Filter: a.managementRepoFilter, Translate: a.tr, Short: a.short,
		Origins: func() map[string]string {
			return a.discussionWorkspaces().Origins(func(p *page) string { return p.Title() })
		},
	}
	view := source.Project(a.noteManager, state, catalog)
	m.OwnerKey, m.MenuToken, m.Repositories = view.OwnerKey, view.MenuToken, view.Repositories
	m.RepoFilter, m.Drafts, m.SelectedClient, m.Grants = view.RepoFilter, view.Drafts, view.SelectedClient, view.Grants
	if view.NoDrafts != "" {
		m.Labels.NoDrafts = view.NoDrafts
	}
	if view.ShowCredential {
		m.Secret = a.collaboration.local.DisplayedSecret(view.SelectedClient)
	}
	return state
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
	next, pending, err := a.noteManager.Settle(a.managementDestination, func(id string) (string, bool, error) {
		result, ok := a.UICommandResult(id)
		return result.Status, ok, managementCommandError(result)
	})
	a.noteManager = next
	if err != nil {
		a.managementRestoreFailed(err.Error())
		return
	}
	if pending == nil {
		return
	}
	current := a.current()
	d, err := pending.Resume(current != nil && !current.unavailable.Present(), func() string { return a.collaborationSpace(current) }, func() collaboration.State { return a.collaboration.store.Management() }, a.collaboration.local)
	if err == nil {
		err = a.restoreManagementDraft(current, d)
	}
	if err != nil {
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
