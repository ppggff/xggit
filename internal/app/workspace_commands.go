package app

// Cross-feature coordination. Resolve stable targets and publish tab changes under the
// original execution.

import (
	"fmt"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/workspace"
	"xggit/internal/pagekind"
	"xggit/internal/workspacenav"
)

type workspaceSummary = feature.WorkspaceSummary

type workspaceHost struct {
	featureHost
	owner *session
	page  *page
}

func (h workspaceHost) PageRange() (int, int) {
	if h.owner == nil {
		return -1, 0
	}
	return h.owner.pages.IndexOf(h.page), h.owner.pages.Len()
}
func (h workspaceHost) Coordinate(change workspace.Change) (feature.Intent[workspace.Host], error) {
	v, err := h.a.resolveWorkspace(change)
	if err != nil {
		return nil, err
	}
	return coordinateWorkspace[workspace.Host](h.a, v), nil
}

type workspaceIntent struct {
	owner  *session
	page   *page
	guard  cmdkernel.Guard
	change workspace.Change
	close  []*page
}

func workspaceOf(e *cmdexec.Execution) *workspaceIntent { return cmdexec.ValueOf[workspaceIntent](e) }

func (a *App) repositoryCommandKey(s *session) string {
	if ref, ok := a.catalogRefForSession(s); ok {
		return ref.SourceID
	}
	return s.repo.Identity()
}

func (a *App) resolveWorkspace(change workspace.Change) (*workspaceIntent, error) {
	s, p, err := workspace.Locate(change, a.closing, a.sessions, a.catalogSessionMatches, (*session).current, a.commandOwnerPage)
	if err != nil {
		return nil, err
	}
	closeTargets, err := workspace.ClosingRange(change, s.pages, p, s.unavailable.Present(), p.restoreParked(), a.win != nil || a.uiPost != nil)
	if err != nil {
		return nil, err
	}
	current := a.current()
	if current != nil && change.Leaves(current == s, current.current() == p, slices.Contains(closeTargets, current.current())) {
		if err := a.handoffCollaborationInput(current, current.current()); err != nil {
			return nil, err
		}
	}
	return &workspaceIntent{owner: s, page: p, guard: a.historyOwnerGuard(s, p), change: change, close: closeTargets}, nil
}
func (a *App) beginWorkspace(v *workspaceIntent) (feature.Start, error) {
	if !a.sessions.Contains(v.owner) || !v.owner.pages.Contains(v.page) {
		return feature.Start{}, fmt.Errorf("目标仓库或页面已关闭，请重新选择")
	}
	repos, pages := workspace.Next(v.change, a.sessions, v.owner.pages, v.owner, v.page, v.close)
	next := workspaceTabs{repos, v.owner, pages}
	target := cmdkernel.Target{Owner: v.guard.Owner, DestinationPageID: v.page.ID(), Facts: cmdkernel.Facts{feature.WorkspaceFact.Of(next.value(a, v.owner, v.page))}}
	return feature.Start{Guard: v.guard, Target: target, Release: func() { v.owner = nil; v.page = nil; v.close = nil }}, nil
}

func (a *App) applyWorkspace(e *cmdexec.Execution) error {
	v := workspaceOf(e)
	s, p := v.owner, v.page
	live := a.liveHistoryGuard(s, p)
	if err := workspace.Recheck(v.change, v.guard.Matches(live), a.sessions, s, func(owner *session) workspacenav.Tabs[*page] { return owner.pages }, p, v.close); err != nil {
		return err
	}
	before := e.Kernel.Result.Target.Clone()
	current := a.workspaceTabs(s)
	repos, pages := workspace.Next(v.change, current.repositories, current.pages, s, p, v.close)
	next := workspaceTabs{repos, s, pages}
	feature.WorkspaceFact.Set(&before, current.value(a, s, p))
	after := before.Clone()
	feature.WorkspaceFact.Set(&after, next.value(a, s, p))

	handoff, err := v.change.Handoff(s.undoRun.progress.Busy(), func() bool { return undoProjectionOf(e) == nil })
	if err != nil {
		return err
	}
	var undo []undoCommand
	if handoff.SaveClosed {
		if a.current() == s && slices.Contains(v.close, s.current()) {
			a.captureSidebarComponentReading(s)
		}
		undo = workspace.ForUndo(s.pages, v.close, pageSnapshot, func(p *page, v *savedPage, index int) undoCommand {
			return undoCommand{Stored: savedUndo{Kind: (workspace.ClosedPage{}).Kind(), PageID: p.ID(), Closed: v, Index: index}}
		})
	}
	effects := workspace.Effects(v.change, before, after, v.close, func(target *page) (string, *workspaceSummary, *workspaceSummary) {
		return target.ID(), current.value(a, s, target), next.value(a, s, target)
	})
	err = e.Kernel.Commit(live, effects, func() cmdkernel.StateToken {
		switch {
		case handoff.CancelActive:
			cancelResultOpen(a.current())
			if handoff.StopPage {
				cancelResultOpen(s)
				s.stopWorktreeRead()
				stopLegacyLocation(s)
			}
		case handoff.CloseTabs:
			for _, target := range v.close {
				a.retirePage(s, target)
			}
			for _, saved := range undo {
				stageUndo(e, s, saved)
			}
		case handoff.RetireRepository:
			a.retireRepository(s)
		}
		next.install(a)
		return a.uiStateToken()
	})
	if err != nil {
		return err
	}
	var parked, offline, history bool
	if v.change.Activates() {
		a.bindCommandRepository(s)
		parked, offline, history = p.restoreParked(), s.unavailable.Present(), p.Kind() == pagekind.History
	}
	switch v.change.Followup(parked, offline, history) {
	case workspace.SaveSessions:
		a.captureSessions()
		a.save()
	case workspace.RestoreReading:
		// Only resume the read. The activation has already committed.
		a.readRestoredPage(s, p)
	case workspace.RememberHistory:
		a.rememberLoadedReadingPage(p)
	case workspace.RememberPage:
		a.rememberNavigator(navCandidate{Kind: "page", Owner: s, Page: p, Common: p.repo.Identity(), Worktree: p.repo.Path, Title: p.Title()})
	}
	return nil
}
