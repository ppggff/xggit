package app

// Cross-feature coordination. Apply the selected commits and coordinate their detail,
// comparison and navigation tasks.

import (
	"fmt"
	"xggit/internal/feature"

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
	old := p.repo.EmptyTree
	if len(c.Parents) > 0 {
		old = c.Parents[0]
	}
	if c.Shallow {
		old = ""
	}
	p.installPageState(p.WithComparison(gitread.Comparison{Old: old, New: c.OID}))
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
	if intent.reuse == nil && !intent.ready {
		p.stopDetailRead()
		p.stopStatsRead()
		p.stopFileRead()
		p.stopTreeRead()
	}
	facts := []cmdkernel.Effect{intent.choice.Effect(p.timeline)}
	swap := func() cmdkernel.StateToken {
		p.endVisit()
		p.timeline = p.timeline.WithChoice(intent.choice)
		if intent.reveal && intent.choice.Row() >= 0 {
			p.revealHistoryRow(intent.choice.Row(), ui.Center)
		}
		switch len(intent.chosen) {
		case 1:
			if intent.ready || intent.reuse != nil {
				a.revealGraphLane(p)
			} else {
				a.applySelectedCommitState(p, intent.chosen[0])
			}
		case 2:
			p.installPageState(p.WithCommit(intent.chosen[0]).WithMode(0).WithScope("").WithComparison(gitread.Comparison{Old: intent.chosen[1].OID, New: intent.chosen[0].OID}))
			p.installComparisonState(p.compare.WithEnds([2]gitread.Commit{intent.chosen[1], intent.chosen[0]}))
		default:
			p.clearCommitDetailsState("请选择一个或两个提交")
		}
		if len(intent.chosen) != 2 {
			p.installComparisonState(p.compare.WithOnly(false))
		}
		if intent.reuse != nil {
			// The running read already waits for this very selection.
			p.installPendingDetail(p.detail.ChangeSelection())
		} else {
			p.installPendingDetail(p.detail.Retarget(len(intent.chosen) > 0 && !intent.ready))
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
	if len(intent.chosen) > 0 && !intent.ready {
		a.readCommandDetail(e, p)
	}
	return nil
}
