package app

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// guardedIntent is a prepared target whose command reads in the background.
type guardedIntent interface {
	// taskGuard describes the live state a result must still match.
	taskGuard(a *App, generation uint64) cmdkernel.Guard
}

func (a *App) typedTaskGuard(e *cmdexec.Execution, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	if collaborationOf(e) != nil {
		v := collaborationOf(e)
		if j != &v.page.sourceJob {
			return cmdkernel.Guard{}
		}
		g := a.liveOpenPageGuard(v.owner, v.page)
		g.Requests = []cmdkernel.RequestFence{{Lane: "collaboration-source", Generation: generation}}
		return g
	}
	if undoOf(e) != nil {
		return a.undoReplayTaskGuard(undoOf(e), j, generation)
	}
	if auxiliaryOf(e) != nil {
		if step := auxiliaryOf(e).step; step != nil {
			return step.TaskGuard(generation)
		}
		return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "auxiliary-job", Generation: generation}}}
	}
	if v := clipboardOf(e); v != nil {
		guard := a.liveOpenPageGuard(v.owner, v.page)
		guard.Requests = []cmdkernel.RequestFence{{Lane: "commit-info", Generation: generation}}
		return guard
	}
	if lifecycleOf(e) != nil {
		return a.readLifecycleGuard(e, j, generation)
	}
	if v, ok := cmdexec.IntentAs[feature.Reader](e); ok {
		return v.TaskGuard(generation)
	}
	if directoryOf(e) != nil {
		return a.directoryGuard(directoryOf(e), &generation)
	}
	if v, ok := cmdexec.IntentAs[guardedIntent](e); ok {
		return v.taskGuard(a, generation)
	}
	if fileOf(e) != nil {
		return a.fileSelectionGuard(fileOf(e), &generation)
	}
	if locateOf(e) != nil {
		v := locateOf(e)
		if !v.originGuard.Matches(a.liveLocationOrigin(v)) {
			return cmdkernel.Guard{}
		}
		if j == &v.source.locationJob {
			g := a.liveHistoryGuard(v.owner, v.history)
			if g.Owner.PageID == "" {
				return g
			}
			g.Requests = []cmdkernel.RequestFence{{Lane: "selection", Generation: v.history.selected.Revision()}, {Lane: "history", Generation: v.history.primaryJob.Seq}, {Lane: "job", Generation: generation}}
			return g
		}
	}
	return a.historyReadGuard(e, generation)
}
