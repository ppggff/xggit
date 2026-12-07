package app

import (
	"xggit/internal/versionfiles"
)

// A repository/source transition owns this consequence through its original
// execution. Painting and ui.state do not close panels or cancel tasks.
func (a *App) coordinateVersionFilesContext(e *uiCommandExecution) {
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
	owner, generation, running := v.owner, v.owner.versionFilesJob.seq, v.owner.versionFilesJob.busy
	effects := []commandKernelEffect{{Kind: "version-files.context.invalidated", Before: commandKernelTarget{VersionFiles: &before}, After: commandKernelTarget{VersionFiles: &after}}}
	if running {
		b := commandKernelTarget{Task: &commandKernelJob{Name: "version-files", Generation: generation}}
		if c := owner.versionFilesJob.command; c != nil {
			b.Task.ExecutionID = c.execution.result.RequestID
		}
		z := b.clone()
		z.Task.Requested = true
		effects = append(effects, commandKernelEffect{Kind: "task.cancel.requested", Before: b, After: z})
	}
	err := e.kernel.commitGuard(commandKernelGuard{}, commandKernelGuard{}, effects, func() UIStateToken {
		v.inputSession++
		v.State, v.epoch, v.readEpoch = state, after.Epoch, after.ReadEpoch
		v.focusQuery, v.focusRevision = false, false
		if removed {
			v.owner = nil
		}
		if running && owner.versionFilesJob.seq == generation {
			owner.versionFilesJob.stop()
		}
		return a.uiStateToken()
	})
	if err != nil {
		e.fail("coordination_failed", err.Error())
	}
}

func (a *App) retireVersionFileActivations(current *uiCommandExecution) {
	for _, e := range a.commands.executions {
		if e == current || e.lifecycle == nil || e.lifecycle.fixedFile == nil || !e.kernel.running() {
			continue
		}
		v := e.lifecycle.fixedFile
		if v.published || a.fixedFileFence(v) {
			continue
		}
		e.kernel.cancel("superseded", "版本文件选择已变化")
		for _, ref := range a.commandJobRefs() {
			if ref.job.command != nil && ref.job.command.execution == e {
				ref.job.stop()
			}
		}
	}
}

func (a *App) retireFixedFileSource(owner *session, current *uiCommandExecution) {
	if owner == nil {
		return
	}
	for _, e := range a.commands.executions {
		if e == current || !e.kernel.running() || e.lifecycle == nil || e.lifecycle.fixedFile == nil {
			continue
		}
		v := e.lifecycle.fixedFile
		if v.owner != owner || v.published {
			continue
		}
		e.kernel.cancel("superseded", "后续导航已替换固定文件打开请求")
		for _, ref := range a.commandJobRefs() {
			if ref.job.command != nil && ref.job.command.execution == e {
				ref.job.stop()
			}
		}
	}
}

// A reused lazy page is not navigation success until its snapshot-owned read
// has restored actual content. The explicit activation owns that continuation;
// no public command is replayed and no additional user root is created.
func (a *App) coordinateFixedFileRestore(e *uiCommandExecution) {
	if e.lifecycle == nil || e.lifecycle.fixedFile == nil || e.kernel.result.Error != nil {
		return
	}
	v := e.lifecycle.fixedFile
	p := v.cached
	if p == nil || v.published || !a.fixedFileFence(v) {
		return
	}
	if !v.cachedPrimaryPublished && len(e.kernel.result.Receipts) > 0 {
		last := e.kernel.result.Receipts[len(e.kernel.result.Receipts)-1]
		for _, effect := range last.Effects {
			if effect.After.Lifecycle == nil || effect.After.Lifecycle.PageID != p.id || effect.After.Body == nil {
				continue
			}
			body := effect.After.Body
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
