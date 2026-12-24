package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/pagekind"
)

type workspaceSummary struct {
	ActiveRepository string `json:"activeRepository"`
	ActiveSourceID   string `json:"activeSourceId,omitempty"`
	ActivePage       string `json:"activePage"`
	RepositoryOpen   bool   `json:"repositoryOpen"`
	PageOpen         bool   `json:"pageOpen"`
}

var workspaceFact = cmdkernel.NewFact[workspaceSummary](360, "workspace")

type workspaceIntent struct {
	owner *session
	page  *page
	guard cmdkernel.Guard
	id    string
	mode  string
	close []*page
}

func workspaceOf(e *cmdexec.Execution) *workspaceIntent { return cmdexec.ValueOf[workspaceIntent](e) }

func closingPageTargets(s *session, p *page, mode string) []*page {
	index := s.pages.IndexOf(p)
	if index < 0 {
		return nil
	}
	var targets []*page
	for i, tab := range s.pages.All() {
		if i == 0 {
			continue
		}
		if mode == "" && i == index || mode == "others" && i != index || mode == "left" && i < index || mode == "right" && i > index {
			targets = append(targets, tab)
		}
	}
	return targets
}

func workspaceCommand(id string) bool {
	return id == "repo.activate" || id == "repo.close" || id == "page.activate" || id == "page.close"
}

func (a *App) repositoryCommandKey(s *session) string {
	if ref, ok := a.catalogRefForSession(s); ok {
		return ref.SourceID
	}
	return s.repo.Identity()
}

func (a *App) resolveWorkspace(id string, args cmdexec.Args) (*workspaceIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	var s *session
	var p *page
	if id == "repo.activate" || id == "repo.close" {
		if args.Repository == "" {
			s = a.current()
		} else {
			for _, candidate := range a.sessions.All() {
				if a.catalogSessionMatches(candidate, args.Repository) {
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
		s, p, err = a.commandOwnerPage(args, func(p *page) bool { return p != nil })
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
	if id == "page.close" {
		closeTargets = closingPageTargets(s, p, args.Mode)
		if len(closeTargets) == 0 {
			if args.Mode == "" {
				return nil, fmt.Errorf("主历史页面不能关闭")
			}
			return nil, fmt.Errorf("没有可关闭的页面")
		}
	}
	if (id == "page.activate" || id == "repo.activate") && s.unavailable == nil && p.restoreParked() && a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	current := a.current()
	detach := false
	if current != nil {
		switch id {
		case "repo.activate":
			detach = current != s
		case "page.activate":
			detach = current != s || current.current() != p
		case "repo.close":
			detach = current == s
		case "page.close":
			detach = current == s && slices.Contains(closeTargets, current.current())
		}
	}
	if detach {
		if err := a.handoffCollaborationInput(current, current.current()); err != nil {
			return nil, err
		}
	}
	return &workspaceIntent{owner: s, page: p, guard: a.historyOwnerGuard(s, p), id: id, mode: args.Mode, close: closeTargets}, nil
}

func (a *App) newWorkspaceExecution(result cmdexec.Result, v *workspaceIntent) (*cmdexec.Execution, error) {
	if !a.sessions.Contains(v.owner) || !v.owner.pages.Contains(v.page) {
		return nil, fmt.Errorf("目标仓库或页面已关闭，请重新选择")
	}
	current := a.workspaceTabs(v.owner)
	target := cmdkernel.Target{Owner: v.guard.Owner, DestinationPageID: v.page.id, Facts: cmdkernel.Facts{workspaceFact.Of(current.after(v).value(a, v.owner, v.page))}}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: v.guard, Target: target})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() { v.owner = nil; v.page = nil; v.close = nil }
	return e, nil
}

func (a *App) applyWorkspace(e *cmdexec.Execution) error {
	v := workspaceOf(e)
	s, p := v.owner, v.page
	live := a.liveHistoryGuard(&historySelectionIntent{owner: s, page: p})
	if !v.guard.Matches(live) || !a.sessions.Contains(s) || !s.pages.Contains(p) || v.id == "repo.activate" && s.current() != p {
		return fmt.Errorf("目标仓库或页面已关闭，请重新选择")
	}
	if v.id == "page.close" && !slices.Equal(v.close, closingPageTargets(s, p, v.mode)) {
		return fmt.Errorf("原关闭范围已变化")
	}
	before := e.Kernel.Result.Target.Clone()
	current := a.workspaceTabs(s)
	next := current.after(v)
	workspaceFact.Set(&before, current.value(a, s, p))
	after := before.Clone()
	workspaceFact.Set(&after, next.value(a, s, p))
	kinds := map[string]string{"repo.activate": "repository.activated", "repo.close": "repository.closed", "page.activate": "page.activated", "page.close": "page.closed"}
	effects := []cmdkernel.Effect{{Kind: kinds[v.id], Before: before, After: after}}
	var undo []undoCommand
	if v.id == "page.close" && !s.undo.busy {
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
	if v.id == "page.close" {
		effects = effects[:0]
		for _, target := range v.close {
			from, to := before.Clone(), after.Clone()
			from.DestinationPageID, to.DestinationPageID = target.id, target.id
			workspaceFact.Set(&from, current.value(a, s, target))
			workspaceFact.Set(&to, next.value(a, s, target))
			effects = append(effects, cmdkernel.Effect{Kind: kinds[v.id], Before: from, After: to})
		}
	}
	err := e.Kernel.Commit(live, effects, func() cmdkernel.StateToken {
		switch v.id {
		case "repo.activate", "page.activate":
			cancelResultOpen(a.current())
			if v.id == "page.activate" {
				cancelResultOpen(s)
				s.workJob.Stop()
				stopLegacyLocation(s)
			}
		case "page.close":
			for _, target := range v.close {
				a.retirePage(s, target)
			}
			for _, saved := range undo {
				stageUndo(e, s, saved)
			}
		case "repo.close":
			a.retireRepository(s)
		}
		next.install(a)
		return a.uiStateToken()
	})
	if err != nil {
		return err
	}
	if v.id == "repo.close" {
		a.captureSessions()
		a.save()
		return nil
	}
	if v.id == "repo.activate" || v.id == "page.activate" {
		a.bindCommandRepository(s)
		if p.restoreParked() && s.unavailable == nil {
			// Selection is applied. Read-only recovery is not another execution
			// of this navigation command, nor a replay of saved actions.
			a.readRestoredPage(s, p)
		} else if v.id == "page.activate" {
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
	data, err := json.Marshal(pageSnapshot(p))
	if err != nil || len(data) > 256<<10 {
		return nil
	}
	var copied savedPage
	if json.Unmarshal(data, &copied) != nil {
		return nil
	}
	return &undoCommand{kind: "close-page", pageID: p.id, closed: &copied, index: index}
}
