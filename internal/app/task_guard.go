package app

// Cross-feature coordination. Obtain the active intent's task guard for the current slot and
// generation.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/tasks"
)

// guardedIntent is a prepared target whose command reads in the background.
type guardedIntent interface {
	// taskGuard describes the live state a result must still match.
	taskGuard(a *App, generation uint64) cmdkernel.Guard
}

func (a *App) typedTaskGuard(e *cmdexec.Execution, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	if v := workspaceOf(e); v != nil {
		return a.liveHistoryGuard(v.owner, v.page)
	}
	if v := collaborationOf(e); v != nil {
		return tasks.DiscussionGuard(j == v.page.sourceReadSlot(), generation, func() cmdkernel.Guard { return a.liveOpenPageGuard(v.owner, v.page) })
	}
	if v := undoOf(e); v != nil {
		return a.undoReplayTaskGuard(v, j, generation)
	}
	if v := auxiliaryOf(e); v != nil {
		return tasks.AuxiliaryGuard(v.step, generation)
	}
	if v := clipboardOf(e); v != nil {
		return tasks.ClipboardGuard(a.liveOpenPageGuard(v.owner, v.page), generation)
	}
	if lifecycleOf(e) != nil {
		return a.readLifecycleGuard(e, j, generation)
	}
	if v, ok := cmdexec.IntentAs[feature.Reader](e); ok {
		return v.TaskGuard(generation)
	}
	if v, ok := cmdexec.IntentAs[guardedIntent](e); ok {
		return v.taskGuard(a, generation)
	}
	if v := locateOf(e); v != nil {
		guard, handled := tasks.LocationGuard(v.originGuard, a.liveLocationOrigin(v), generation,
			func() bool { return j == v.source.locationReadSlot() },
			func() cmdkernel.Guard { return a.liveHistoryGuard(v.owner, v.history) },
			func() (uint64, uint64) { return v.history.timeline.Selected().Revision(), v.history.primaryJob.Seq })
		if handled {
			return guard
		}
	}
	return a.historyReadGuard(e, generation)
}
