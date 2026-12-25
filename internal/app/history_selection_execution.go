package app

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui"
)

func (a *App) newHistorySelectionExecution(result cmdexec.Result, intent *historySelectionIntent) (*cmdexec.Execution, error) {
	var binding *gitread.Binding
	var err error
	if intent.reuse != nil {
		binding = intent.reuse.Kernel.Binding
	} else if len(intent.chosen) > 0 && !intent.ready {
		binding, err = a.bindingForTask(a.executionForLocation(intent.page.repo.Location()))
		if err != nil {
			return nil, err
		}
	}
	kernel, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: intent.target, Guard: a.historyOwnerGuard(intent.owner, intent.page), Binding: binding})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, kernel, intent)
	kernel.OnTerminal = func() {
		intent.owner = nil
		intent.page = nil
		intent.ids = nil
		intent.chosen = nil
		intent.reuse = nil
	}
	return e, nil
}

func (a *App) activeHistorySelection(p *page) *cmdexec.Execution {
	e := a.commands.active
	if e != nil && selectionOf(e) != nil && selectionOf(e).page == p && e.Kernel.Running() {
		return e
	}
	return nil
}

func (a *App) historyReadGuard(e *cmdexec.Execution, generation uint64) cmdkernel.Guard {
	g := a.liveHistoryGuard(selectionOf(e))
	if g.Owner.PageID == "" {
		return g
	}
	g.Requests = []cmdkernel.RequestFence{{Lane: "selection", Generation: selectionOf(e).page.selected.Revision()}, {Lane: "job", Generation: generation}}
	return g
}

func (a *App) applySelectedCommitState(p *page, c gitread.Commit) {
	p.retargetDetail(false)
	a.revealGraphLane(p)
	p.pageState, p.parent = p.withCommit(c).withMode(0).withSide(0).withScope(""), 0
	old := p.repo.EmptyTree
	if len(c.Parents) > 0 {
		old = c.Parents[0]
	}
	if c.Shallow {
		old = ""
	}
	p.pageState = p.withComparison(gitread.Comparison{Old: old, New: c.OID})
}

func (a *App) applyHistorySelection(e *cmdexec.Execution, intent *historySelectionIntent) error {
	if e == nil || e.Kernel == nil || intent == nil || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask) {
		return fmt.Errorf("历史选择缺少原执行合同")
	}
	s, p := intent.owner, intent.page
	live := a.liveHistoryGuard(intent)
	if live.PageIncarnation == 0 || locateOf(e) == nil && !e.Kernel.Guard.Matches(live) {
		return fmt.Errorf("历史目标已失效")
	}
	s.workJob.Stop()
	if locateOf(e) == nil {
		p.locationJob.Stop()
	}
	if intent.reuse == nil && !intent.ready {
		p.detailJob.Stop()
		p.statsJob.Stop()
		p.fileJob.Stop()
		p.treeJob.Stop()
	}
	after := intent.target.Clone()
	before := intent.before.Clone()
	before.CursorOID = historyGraphCursor(p)
	after.CursorOID = intent.hiddenCursor
	if intent.row >= 0 && intent.row < len(p.graph.Rows) {
		after.CursorOID = p.graph.Rows[intent.row].Commit.OID
	}
	facts := []cmdkernel.Effect{{Kind: "history.selection.applied", Before: before, After: after}}
	swap := func() cmdkernel.StateToken {
		p.comparisonInspection = nil
		p.selected.Replace(intent.ids)
		p.row = intent.row
		p.hiddenGraphCursor = intent.hiddenCursor
		if intent.reveal && intent.row >= 0 {
			p.revealHistoryRow(intent.row, ui.Center)
		}
		switch len(intent.chosen) {
		case 1:
			if intent.ready || intent.reuse != nil {
				a.revealGraphLane(p)
			} else {
				a.applySelectedCommitState(p, intent.chosen[0])
			}
		case 2:
			p.pageState = p.withCommit(intent.chosen[0]).withMode(0).withScope("").withComparison(gitread.Comparison{Old: intent.chosen[1].OID, New: intent.chosen[0].OID})
			p.comparisonEndpoints = [2]gitread.Commit{intent.chosen[1], intent.chosen[0]}
		default:
			p.clearCommitDetailsState("请选择一个或两个提交")
		}
		if len(intent.chosen) != 2 {
			p.comparisonOnly = false
		}
		if intent.reuse != nil {
			// The running read already waits for this very selection.
			p.detail.next.selected, p.detail.next.mode = true, nil
		} else {
			p.retargetDetail(len(intent.chosen) > 0 && !intent.ready)
		}
		return a.uiStateToken()
	}
	var err error
	if task := a.commands.activeTask; task != nil {
		err = task.Kernel.Commit(a.typedTaskGuard(e, task.Slot, task.Generation), facts, swap)
	} else {
		err = e.Kernel.Commit(a.liveHistoryGuard(intent), facts, swap)
	}
	intent.ids = nil // The cache retains bounded semantic targets, not a 100k-key set.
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

func historyReadReplacesDetail(p *page) bool {
	return p.primaryJob.Busy && (p.historyState() == nil || p.listTarget() != nil)
}

func displayedDetailPage(p *page) *page {
	// A same-target read must not remount a live composer under a snapshot's
	// identity. The old immutable body remains installed until publication.
	if p.collaboration.Editing != "" && detailMatchesSnapshot(p) && p.currentPath == p.detail.shown.currentPath && !p.loadingSnapshot {
		return p
	}
	pending := (p.detail.next.selected || p.detailJob.Busy || historyReadReplacesDetail(p) || p.fileJob.Busy && !detailMatchesSnapshot(p)) && p.detail.shown != nil
	if pending && detailMatchesSnapshot(p) && p.currentPath == p.detail.shown.currentPath && p.detail.next.mode == nil {
		return p.detail.shown
	}
	return p
}

// The selected target has no installed details yet. Commands that operate on
// the selection must wait even when the previous snapshot is visible.
func detailTargetPending(p *page) bool {
	return p.detail.next.selected && !detailMatchesSnapshot(p)
}

func renderedDetailPage(p *page) *page {
	if detailTargetPending(p) && p.detail.shown != nil {
		return p.detail.shown
	}
	return displayedDetailPage(p)
}
