package sequence

import (
	"time"
	"xggit/internal/cmdkernel"
)

func (r *Driver) finishFrame(h Coordinator, f *frame, status string, reason *cmdkernel.Error) {
	var summary Run
	if f.parentStep >= 0 {
		view := Clone(r.view)
		view.RequestID, view.DefinitionID, view.Name, view.Revision = f.requestID, f.definition.ID, f.definition.Name, f.definition.Revision
		view.Status, view.Cause, view.HasEffects, view.Error = status, "", f.effect, cmdkernel.CloneError(reason)
		if status != "completed" {
			view.Cause = r.view.Cause
			if view.Cause == "" {
				view.Cause = "failed"
			}
		}
		view.ActionID, view.Finished = f.actionID, time.Now()
		view.Steps = nil
		view.Definitions = map[string]uint64{f.definition.ID: f.definition.Revision}
		view.Total, view.Completed = r.plan.Leaves(f.definition.ID), 0
		parents := map[string]bool{f.requestID: true}
		for _, step := range r.view.Steps {
			if parents[step.ParentID] {
				view.Steps = append(view.Steps, step)
				parents[step.RequestID] = true
				if d := r.plan.Definition(step.CommandID); d != nil {
					view.Definitions[d.ID] = d.Revision
				} else {
					if step.Status == "completed" {
						view.Completed++
					}
				}
			}
		}
		summary = Clone(view)
	} else {
		// The root and the retained run describe the same terminal event.
		summary = Clone(r.view)
	}
	taskStatus := "ok"
	if status != "completed" {
		taskStatus = "failed"
		if status == "canceled" || status == "interrupted" {
			taskStatus = "canceled"
		}
	}
	h.CloseFrame(FrameResult{RequestID: f.requestID, Status: status, TaskStatus: taskStatus, Reason: reason, Summary: summary})
}

func (r *Driver) Stop(h Coordinator, cause string, reason *cmdkernel.Error) {
	if r == nil || r.stopped {
		return
	}
	r.stopped = true
	r.view.Cause = cause
	if reason == nil {
		reason = &cmdkernel.Error{Code: cause, Message: cause}
	}
	if r.waitingIndex >= 0 {
		result := h.CancelChild(cause, reason.Message)
		item := &r.view.Steps[r.waitingIndex]
		item.Status = result.Status
		item.Error = cmdkernel.CloneError(result.Error)
		item.Effect = hasEffects(r.replay != NoReplay, result)
		r.view.HasEffects = r.view.HasEffects || item.Effect
		if len(r.stack) > 0 {
			r.stack[len(r.stack)-1].effect = r.stack[len(r.stack)-1].effect || item.Effect
		}
	}
	status := cause
	if cause == "failed" || cause == "canceled" {
		if r.view.HasEffects {
			status = "partial"
		}
	}
	effects := false
	for i := len(r.stack) - 1; i > 0; i-- {
		f := r.stack[i]
		effects = effects || f.effect
		f.effect = effects
		frameStatus := cause
		if effects && (cause == "failed" || cause == "canceled") {
			frameStatus = "partial"
		}
		r.finishFrame(h, f, frameStatus, reason)
		item := &r.view.Steps[f.parentStep]
		item.Status = frameStatus
		item.Error = cmdkernel.CloneError(reason)
		item.Effect = effects
	}
	r.finish(h, status, reason)
}

func (r *Driver) finish(h Coordinator, status string, reason *cmdkernel.Error) {
	r.stopped = true
	r.view.Status = status
	r.view.Error = cmdkernel.CloneError(reason)
	r.view.Finished = time.Now()
	// A driver can also be stopped before it obtained a root execution.
	if len(r.stack) != 0 {
		r.finishFrame(h, r.stack[0], status, reason)
	}
	h.Complete(Completion{RequestID: r.view.RequestID, DefinitionID: r.view.DefinitionID, Name: r.view.Name, Revision: r.view.Revision, Seal: status != "interrupted"})
	r.plan, r.stack, r.waitingIndex = nil, nil, -1
}
