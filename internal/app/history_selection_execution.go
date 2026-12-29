package app

// Cross-feature coordination. Apply the selected commits and coordinate their detail,
// comparison and navigation tasks.

import (
	"fmt"
	"xggit/internal/feature"
	"xggit/internal/feature/history"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func (a *App) beginHistorySelection(intent *historySelectionIntent) (feature.Start, error) {
	var binding *gitread.Binding
	var err error
	if intent.reuse != nil {
		binding = intent.reuse.Kernel.Binding
	} else if len(intent.chosen) > 0 && !intent.ready {
		binding, err = a.bindingForTask(a.executionForLocation(intent.page.repo.Location()))
		if err != nil {
			return feature.Start{}, err
		}
	}
	return feature.Start{Target: intent.target, Guard: a.historyOwnerGuard(intent.owner, intent.page), Binding: binding, Release: func() {
		intent.owner = nil
		intent.page = nil
		intent.choice = nil
		intent.chosen = nil
		intent.reuse = nil
	}}, nil
}

func (a *App) activeHistorySelection(p *page) *cmdexec.Execution {
	e := a.commands.active
	if e != nil && selectionOf(e) != nil && selectionOf(e).page == p && e.Kernel.Running() {
		return e
	}
	return nil
}

func (a *App) historyReadGuard(e *cmdexec.Execution, generation uint64) cmdkernel.Guard {
	g := a.liveHistoryGuard(selectionOf(e).owner, selectionOf(e).page)
	if g.Owner.PageID == "" {
		return g
	}
	g.Requests = []cmdkernel.RequestFence{{Lane: "selection", Generation: selectionOf(e).page.timeline.Selected().Revision()}, {Lane: "job", Generation: generation}}
	return g
}

func (a *App) applySelectedCommitState(p *page, c gitread.Commit) {
	p.installPendingDetail(p.detail.Retarget(false))
	a.revealGraphLane(p)
	p.installPageState(p.WithCommit(c).WithMode(0).WithSide(0).WithScope(""))
	p.installDetailState(p.info.WithParent(0))
	p.installPageState(p.WithComparison(history.ComparisonFor(c, p.repo.EmptyTree)))
}

func (a *App) applyHistorySelection(e *cmdexec.Execution, intent *historySelectionIntent) error {
	if e == nil || e.Kernel == nil || intent == nil || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask) {
		return fmt.Errorf("历史选择缺少原执行合同")
	}
	s, p := intent.owner, intent.page
	live := a.liveHistoryGuard(intent.owner, intent.page)
	if live.PageIncarnation == 0 || locateOf(e) == nil && !e.Kernel.Guard.Matches(live) {
		return fmt.Errorf("历史目标已失效")
	}
	s.stopWorktreeRead()
	if locateOf(e) == nil {
		p.stopLocationRead()
	}
	plan := intent.choice.Detail(intent.ready, intent.reuse != nil, intent.reveal)
	if plan.StopPrevious {
		p.stopDetailRead()
		p.stopStatsRead()
		p.stopFileRead()
		p.stopTreeRead()
	}
	facts := []cmdkernel.Effect{intent.choice.Effect(p.timeline)}
	swap := func() cmdkernel.StateToken {
		p.endVisit()
		p.timeline = p.timeline.WithChoice(intent.choice)
		if plan.Reveal {
			p.revealHistoryRow(plan.Row, ui.Center)
		}
		switch plan.Action {
		case history.RevealDetail:
			a.revealGraphLane(p)
		case history.SelectCommit:
			a.applySelectedCommitState(p, intent.chosen[0])
		case history.CompareCommits:
			comparison, ends := history.ComparisonPair(intent.chosen[0], intent.chosen[1])
			p.installPageState(p.WithCommit(intent.chosen[0]).WithMode(0).WithScope("").WithComparison(comparison))
			p.installComparisonState(p.compare.WithEnds(ends))
		default:
			p.clearCommitDetailsState("请选择一个或两个提交")
		}
		if plan.Action != history.CompareCommits {
			p.installComparisonState(p.compare.WithOnly(false))
		}
		if plan.Reuse {
			// The running read already waits for this very selection.
			p.installPendingDetail(p.detail.ChangeSelection())
		} else {
			p.installPendingDetail(p.detail.Retarget(plan.Read))
		}
		return a.uiStateToken()
	}
	var err error
	if task := a.commands.activeTask; task != nil {
		err = task.Kernel.Commit(a.typedTaskGuard(e, task.Slot, task.Generation), facts, swap)
	} else {
		err = e.Kernel.Commit(a.liveHistoryGuard(intent.owner, intent.page), facts, swap)
	}
	intent.choice = nil // The cache retains bounded semantic targets, not a 100k-key set.
	if err != nil {
		return err
	}
	if intent.reuse != nil {
		var task *cmdkernel.Task
		task, err = e.Kernel.ReuseRead(intent.reuse.Kernel)
		if err == nil {
			info := e.Kernel.Binding.Info()
			e.Result.Tasks = append(e.Result.Tasks, cmdexec.TaskState{ExecutionID: e.Result.RequestID, ExecutionTaskID: task.State.ID, ReusedExecutionID: intent.reuse.Result.RequestID, Kind: "reused-read", Status: "running", Location: p.repo.Location(), SourceID: e.Kernel.Guard.Owner.SourceID, Binding: &info})
			a.observeCommandTask(e, task.State.ID, "reused-read", "", 0)
		}
		return err
	}
	if plan.Read {
		a.readCommandDetail(e, p)
	}
	return nil
}
