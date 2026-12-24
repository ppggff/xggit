package app

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/versionfiles"
)

// A repository/source transition owns this consequence through its original
// execution. Painting and ui.state do not close panels or cancel tasks.
func (a *App) coordinateVersionFilesContext(e *cmdexec.Execution) {
	v := &a.versionFiles
	if v.owner == nil {
		return
	}
	removed := !a.sessions.Contains(v.owner)
	if !removed && (!v.Open || a.versionFileContext(v.owner)) {
		return
	}
	a.captureFilePickerReading()
	before := a.versionFilesFact()
	state := versionfiles.Invalidate(v.State, removed)
	after := versionFilesDataFact(versionFileState{State: state, restoreList: v.restoreList, epoch: v.epoch + 1, readEpoch: v.readEpoch + 1})
	owner, generation, running := v.owner, v.owner.versionFilesJob.Seq, v.owner.versionFilesJob.Busy
	effects := []cmdkernel.Effect{{Kind: "version-files.context.invalidated", Before: cmdkernel.Target{Facts: cmdkernel.Facts{versionFilesFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{versionFilesFact.Of(&after)}}}}
	if running {
		b := cmdkernel.Target{Facts: cmdkernel.Facts{feature.TaskFact.Of(&feature.TaskSummary{Name: "version-files", Generation: generation})}}
		if c := owner.versionFilesJob.Command; c != nil {
			feature.TaskFact.In(b).ExecutionID = c.Execution.Result.RequestID
		}
		z := b.Clone()
		feature.TaskFact.In(z).Requested = true
		effects = append(effects, cmdkernel.Effect{Kind: "task.cancel.requested", Before: b, After: z})
	}
	err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, effects, func() cmdkernel.StateToken {
		v.inputSession++
		v.State, v.epoch, v.readEpoch = state, after.Epoch, after.ReadEpoch
		v.focusQuery, v.focusRevision = false, false
		if removed {
			v.owner = nil
		}
		if running && owner.versionFilesJob.Seq == generation {
			owner.versionFilesJob.Stop()
		}
		return a.uiStateToken()
	})
	if err != nil {
		e.Fail("coordination_failed", err.Error())
	}
}

func (a *App) retireVersionFileActivations(current *cmdexec.Execution) {
	for _, e := range a.commands.executions {
		if e == current || lifecycleOf(e) == nil || lifecycleOf(e).fixedFile == nil || !e.Kernel.Running() {
			continue
		}
		v := lifecycleOf(e).fixedFile
		if v.published || a.fixedFileFence(v) {
			continue
		}
		e.Kernel.Cancel("superseded", "版本文件选择已变化")
		for _, ref := range a.commandJobRefs() {
			if ref.job.Command != nil && ref.job.Command.Execution == e {
				ref.job.Stop()
			}
		}
	}
}

func (a *App) retireFixedFileSource(owner *session, current *cmdexec.Execution) {
	if owner == nil {
		return
	}
	for _, e := range a.commands.executions {
		if e == current || !e.Kernel.Running() || lifecycleOf(e) == nil || lifecycleOf(e).fixedFile == nil {
			continue
		}
		v := lifecycleOf(e).fixedFile
		if v.owner != owner || v.published {
			continue
		}
		e.Kernel.Cancel("superseded", "后续导航已替换固定文件打开请求")
		for _, ref := range a.commandJobRefs() {
			if ref.job.Command != nil && ref.job.Command.Execution == e {
				ref.job.Stop()
			}
		}
	}
}

// A reused lazy page is not navigation success until its snapshot-owned read
// has restored actual content. The explicit activation owns that continuation;
// no public command is replayed and no additional user root is created.
func (a *App) coordinateFixedFileRestore(e *cmdexec.Execution) {
	if lifecycleOf(e) == nil || lifecycleOf(e).fixedFile == nil || e.Kernel.Result.Error != nil {
		return
	}
	v := lifecycleOf(e).fixedFile
	p := v.cached
	if p == nil || v.published || !a.fixedFileFence(v) {
		return
	}
	if !v.cachedPrimaryPublished && len(e.Kernel.Result.Receipts) > 0 {
		last := e.Kernel.Result.Receipts[len(e.Kernel.Result.Receipts)-1]
		for _, effect := range last.Effects {
			if feature.LifecycleFact.In(effect.After) == nil || feature.LifecycleFact.In(effect.After).PageID != p.id || bodyFact.In(effect.After) == nil {
				continue
			}
			body := bodyFact.In(effect.After)
			if body.Status == "ready" && (body.Kind == "history" || body.Kind == "blame") {
				v.cachedPrimaryPublished = true
			}
		}
	}
	if !v.cachedPrimaryPublished || !primaryPageReady(p) {
		return
	}
	if err := a.publishFixedFileNavigation(e, p, false); err != nil {
		a.commandContentFailure(err)
	}
}
