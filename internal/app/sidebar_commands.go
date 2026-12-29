package app

// Cross-feature coordination. A prepared interaction stays bound to one workspace,
// repository, page, projection and storage generation. Only detached row and expansion values
// leave the projection builder. In particular, its temporary session copy is never returned
// to a UI caller.

import (
	"fmt"
	"xggit/internal/feature"
	"xggit/internal/feature/sidebar"
	"xggit/internal/refname"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/sessionstate"
)

func (a *App) sidebarRowsSnapshot(s *session) ([]sideRow, sidebar.Folds) {
	return a.cachedSidebarRows(s, nil).Snapshot()
}

// A workspace observation supplies the repository snapshot once for all its
// pages. Independent callers pass nil and check the live refs on every query.
func (a *App) cachedSidebarRows(s *session, refs *sidebar.ReferenceCache) sidebar.Projection {
	if s == nil || s.current() == nil {
		return sidebar.Projection{}
	}
	if refs == nil {
		refs = s.referenceLookup()
	}
	result := a.sidebarSource(s).Project(s.current().sidebarRowsProjection, refs.Token(), s.current().repo, a.prefs.HashLength, func() ([]sideRow, sidebar.State) {
		view := detachedSidebarContext(s)
		rows := a.buildSidebarRows(&view, a.sortedRefs(s))
		return rows, view.current().sidebar
	})
	if s.current().sidebarRowsProjection.Key() != result.Key() {
		s.current().sidebarRowsProjection = result
	}
	return result
}
func (a *App) sidebarContainerRows(s *session, rows []sideRow, view sidebar.Folds) []sideRow {
	expanded := detachedSidebarContext(s)
	expanded.current().sidebar = expanded.current().sidebar.OpeningAll(rows, view.Collapsed)
	return a.buildSidebarRows(&expanded, a.sortedRefs(s))
}
func (a *App) sidebarBinding(s *session, p *page) sidebar.Binding {
	if s == nil || p == nil {
		return sidebar.Binding{}
	}
	return sidebar.Binding{Run: a.commands.run, Epoch: s.commandEpoch, Instance: p.commandInstance, Mount: fmt.Sprintf("%p:%p", s, p), Repository: p.repo, Cursor: p.sidebar.Cursor()}
}
func (a *App) sidebarProjectionToken(s *session) string {
	if s == nil {
		return ""
	}
	return a.cachedSidebarRows(s, nil).Token(a.sidebarBinding(s, s.current()))
}
func (a *App) sidebarPageToken(s *session, p *page) string {
	if s == nil || p == nil {
		return ""
	}
	context := sidebarContext(s, p)
	return a.cachedSidebarRows(&context, nil).Token(a.sidebarBinding(s, p))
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
	request := sidebar.Request{Direction: direction, Key: key, Token: token, Expanded: expanded}
	plan, err := request.Plan(s.current().sidebar, sidebar.Environment{
		Epoch: s.commandEpoch, Available: s.repo != nil && !s.unavailable.Present(), Writable: a.resume != nil && !a.resume.blocked && a.resume.store != nil,
		Token:    func() string { return a.sidebarPageToken(owner, target) },
		Snapshot: func() ([]sidebar.Row, sidebar.Folds) { return a.sidebarRowsSnapshot(s) },
		Containers: func(rows []sidebar.Row, view sidebar.Folds) []sidebar.Row {
			return a.sidebarContainerRows(s, rows, view)
		},
		Project: func(next sidebar.State) []sidebar.Row {
			candidate := detachedSidebarContext(s)
			candidate.current().sidebar = next
			nextRows, _ := a.sidebarRowsSnapshot(&candidate)
			return nextRows
		},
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

func (a *App) sidebarFront() sidebar.Front {
	s := a.current()
	front := sidebar.Front{Covered: a.workspaceModalOpen(), Closing: a.closing, Window: a.win != nil || a.uiPost != nil}
	if s != nil && s.current() != nil {
		front.Present, front.Page, front.Unavailable = true, s.current().ID(), s.repo == nil || s.unavailable.Present()
		front.Binding = a.sidebarBinding(s, s.current())
		front.RepositoryMatches = func(id string) bool { return a.catalogSessionMatches(s, id) }
		front.Project = func() sidebar.Projection { return a.cachedSidebarRows(s, nil) }
		front.HasHistory = func(target string) bool { return refname.HasHistory(s.refs, target) }
	}
	return front
}

func (a *App) coordinateSidebar(v *sidebarInteractionIntent, err error) (feature.Intent[sidebar.Host], error) {
	if err != nil {
		return nil, err
	}
	return linkSidebar[sidebar.Host](a, v), nil
}
