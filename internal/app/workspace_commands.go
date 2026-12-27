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
)

type workspaceSummary = workspace.Summary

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

func closingPageTargets(s *session, p *page, mode string) []*page {
	return workspace.Closing(s.pages, p, mode)
}
func workspaceCommand(id string) bool { return workspace.IsCommand(id) }

func (a *App) repositoryCommandKey(s *session) string {
	if ref, ok := a.catalogRefForSession(s); ok {
		return ref.SourceID
	}
	return s.repo.Identity()
}

func (a *App) resolveWorkspace(change workspace.Change) (*workspaceIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	var s *session
	var p *page
	if change.RepositoryTarget() {
		if change.Repository == "" {
			s = a.current()
		} else {
			for _, candidate := range a.sessions.All() {
				if a.catalogSessionMatches(candidate, change.Repository) {
					if s != nil {
						return nil, fmt.Errorf("仓库目标不唯一，请指定来源")
					}
					s = candidate
				}
			}
		}
		if s != nil {
			p = s.current()
		}
	} else {
		var err error
		s, p, err = a.commandOwnerPage(cmdexec.Address{Page: change.Page, Repository: change.Repository}, func(p *page) bool { return p != nil })
		if err != nil {
			return nil, err
		}
	}
	if s == nil || p == nil {
		return nil, fmt.Errorf("目标仓库或页面已关闭，请重新选择")
	}
	if !s.pages.Contains(p) {
		return nil, fmt.Errorf("目标页面已关闭，请重新选择")
	}
	var closeTargets []*page
	if change.Action == workspace.ClosePage {
		if reason := workspace.CloseReason(s.pages.IndexOf(p), s.pages.Len(), change.Mode); reason != "" {
			return nil, fmt.Errorf("%s", reason)
		}
		closeTargets = closingPageTargets(s, p, change.Mode)
	}
	if change.NeedsWindow(s.unavailable.Present(), p.restoreParked()) && a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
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
	current := a.workspaceTabs(v.owner)
	target := cmdkernel.Target{Owner: v.guard.Owner, DestinationPageID: v.page.id, Facts: cmdkernel.Facts{workspace.WorkspaceFact.Of(current.after(v).value(a, v.owner, v.page))}}
	return feature.Start{Guard: v.guard, Target: target, Release: func() { v.owner = nil; v.page = nil; v.close = nil }}, nil
}

func (a *App) applyWorkspace(e *cmdexec.Execution) error {
	v := workspaceOf(e)
	s, p := v.owner, v.page
	live := a.liveHistoryGuard(s, p)
	if !v.guard.Matches(live) || !a.sessions.Contains(s) || !s.pages.Contains(p) || v.change.Action == workspace.ActivateRepository && s.current() != p {
		return fmt.Errorf("目标仓库或页面已关闭，请重新选择")
	}
	if v.change.Action == workspace.ClosePage && !slices.Equal(v.close, closingPageTargets(s, p, v.change.Mode)) {
		return fmt.Errorf("原关闭范围已变化")
	}
	before := e.Kernel.Result.Target.Clone()
	current := a.workspaceTabs(s)
	next := current.after(v)
	workspace.WorkspaceFact.Set(&before, current.value(a, s, p))
	after := before.Clone()
	workspace.WorkspaceFact.Set(&after, next.value(a, s, p))
	effects := []cmdkernel.Effect{v.change.Effect(before, after)}
	var undo []undoCommand
	if v.change.Action == workspace.ClosePage && !s.undoRun.busy {
		if undoProjectionOf(e) == nil {
			return fmt.Errorf("缺少原关闭页面撤销发布合同")
		}
		if a.current() == s && slices.Contains(v.close, s.current()) {
			a.captureSidebarComponentReading(s)
		}
		for _, target := range slices.Backward(v.close) {
			if saved := prepareClosedPageUndo(s, target); saved != nil {
				undo = append(undo, *saved)
			}
		}
	}
	if v.change.Action == workspace.ClosePage {
		effects = effects[:0]
		for _, target := range v.close {
			from, to := before.Clone(), after.Clone()
			from.DestinationPageID, to.DestinationPageID = target.id, target.id
			workspace.WorkspaceFact.Set(&from, current.value(a, s, target))
			workspace.WorkspaceFact.Set(&to, next.value(a, s, target))
			effects = append(effects, v.change.Effect(from, to))
		}
	}
	err := e.Kernel.Commit(live, effects, func() cmdkernel.StateToken {
		switch v.change.Action {
		case workspace.ActivateRepository, workspace.ActivatePage:
			cancelResultOpen(a.current())
			if v.change.Action == workspace.ActivatePage {
				cancelResultOpen(s)
				s.stopWorktreeRead()
				stopLegacyLocation(s)
			}
		case workspace.ClosePage:
			for _, target := range v.close {
				a.retirePage(s, target)
			}
			for _, saved := range undo {
				stageUndo(e, s, saved)
			}
		case workspace.CloseRepository:
			a.retireRepository(s)
		}
		next.install(a)
		return a.uiStateToken()
	})
	if err != nil {
		return err
	}
	if v.change.Action == workspace.CloseRepository {
		a.captureSessions()
		a.save()
		return nil
	}
	if v.change.Activates() {
		a.bindCommandRepository(s)
		if p.restoreParked() && !s.unavailable.Present() {
			// Selection is applied. Read-only recovery is not another execution
			// of this navigation command, nor a replay of saved actions.
			a.readRestoredPage(s, p)
		} else if v.change.Action == workspace.ActivatePage {
			if p.kind == pagekind.History {
				a.rememberLoadedReadingPage(p)
			} else {
				// Activation records the stable page target, not a claim that its
				// payload is loaded. Preserve existing palette/recent semantics.
				a.rememberNavigator(navCandidate{Kind: "page", Owner: s, Page: p, Common: p.repo.Identity(), Worktree: p.repo.Path, Title: p.title})
			}
		}
	}
	return nil
}

func prepareClosedPageUndo(s *session, p *page) *undoCommand {
	index := s.pages.IndexOf(p)
	if index <= 0 {
		return nil
	}
	copied := workspace.ClosedSnapshot(pageSnapshot(p))
	if copied == nil {
		return nil
	}
	return &undoCommand{kind: (workspace.ClosedPage{}).Kind(), pageID: p.id, closed: copied, index: index}
}
