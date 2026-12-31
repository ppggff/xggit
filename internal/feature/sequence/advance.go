package sequence

import (
	"maps"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func (r *Driver) Schedule(h Coordinator) {
	if r.stopped || r.queued {
		return
	}
	r.queued = true
	fn := func() {
		r.queued = false
		if !r.stopped {
			r.Drive(h)
		}
	}
	h.Post(fn)
}

// Drive is reentrant through command publication and terminal callbacks.
// A running leaf is the barrier for the whole stack.
func (r *Driver) Drive(h Coordinator) {
	if r.stopped || r.driving || len(r.stack) == 0 {
		return
	}
	r.driving = true
	defer func() { r.driving = false }()
	for !r.stopped {
		if h.Closing() {
			r.Stop(h, "interrupted", &cmdkernel.Error{Code: "app_closed", Message: "application closed"})
			return
		}
		if r.waitingIndex >= 0 && !r.resume(h) {
			return
		}
		f := r.stack[len(r.stack)-1]
		if f.index == len(f.definition.Steps) {
			if !r.pop(h, f) {
				return
			}
			continue
		}
		if !r.advance(h, f) {
			return
		}
	}
}

func (r *Driver) resume(h Coordinator) bool {
	result, exports, ready := h.Result()
	if !ready {
		return false
	}
	if result.CommittedToken != nil && r.replay == NoReplay {
		h.Committed(*result.CommittedToken)
	}
	step := &r.view.Steps[r.waitingIndex]
	r.waitingIndex = -1
	step.Status = result.Status
	step.RequestID = result.RequestID
	step.Error = cmdkernel.CloneError(result.Error)
	step.Effect = hasEffects(r.replay != NoReplay, result)
	step.Outputs = exports.Outputs
	frame := r.stack[len(r.stack)-1]
	frame.remember(step.StepID, exports.Origin)
	frame.results[step.StepID] = *step
	frame.effect = frame.effect || step.Effect
	r.view.HasEffects = r.view.HasEffects || step.Effect
	if result.Status != "completed" {
		cause := "failed"
		if result.Status == "canceled" {
			cause = "canceled"
		}
		r.Stop(h, cause, result.Error)
		return false
	}
	r.view.Completed++
	frame.index++
	return true
}

func (r *Driver) pop(h Coordinator, frame *frame) bool {
	r.finishFrame(h, frame, "completed", nil)
	r.stack = r.stack[:len(r.stack)-1]
	if len(r.stack) == 0 {
		r.finish(h, "completed", nil)
		return false
	}
	parent := r.stack[len(r.stack)-1]
	item := &r.view.Steps[frame.parentStep]
	item.Status = "completed"
	item.Effect = frame.effect
	last := frame.results[frame.definition.Steps[len(frame.definition.Steps)-1].ID]
	item.Outputs = maps.Clone(last.Outputs)
	if item.Outputs == nil {
		item.Outputs = map[string]string{}
	}
	item.Outputs["requestId"], item.Outputs["commandId"], item.Outputs["status"] = frame.requestID, frame.definition.ID, "completed"
	delete(item.Outputs, "actionId")
	if frame.actionID != "" {
		item.Outputs["actionId"] = frame.actionID
	}
	parent.remember(item.StepID, frame.origins[last.StepID])
	parent.results[item.StepID] = *item
	parent.effect = parent.effect || frame.effect
	parent.index++
	return true
}

func (r *Driver) advance(h Coordinator, frame *frame) bool {
	step := frame.definition.Steps[frame.index]
	raw, err := Arguments(frame.inputs, frame.results, step)
	idx := len(r.view.Steps)
	r.view.Steps = append(r.view.Steps, Step{StepID: step.ID, ParentID: frame.requestID, CommandID: step.Command, Status: "accepted"})
	if err != nil {
		r.view.Steps[idx].Status = "rejected"
		r.view.Steps[idx].Error = &cmdkernel.Error{Code: "invalid_arguments", Message: err.Error()}
		r.Stop(h, "failed", r.view.Steps[idx].Error)
		return false
	}
	if definition := r.plan.Definition(step.Command); definition != nil {
		inputs, err := Inputs(definition, raw)
		if err != nil {
			r.view.Steps[idx].Status = "rejected"
			r.Stop(h, "failed", &cmdkernel.Error{Code: "invalid_arguments", Message: err.Error()})
			return false
		}
		state := h.Observe()
		result := cmdexec.Result{Version: state.Version, RequestID: state.RequestID, ParentRequestID: frame.requestID, RootRequestID: r.view.RequestID, StepID: step.ID, CommandID: step.Command, Status: "accepted", BeforeToken: state.Token, AfterToken: state.Token, OriginContext: state.Origin}
		child, err := r.newFrame(h, definition, inputs, result, idx)
		if err != nil {
			r.Stop(h, "failed", &cmdkernel.Error{Code: "execution_unavailable", Message: err.Error()})
			return false
		}
		child.inputOrigins = frame.sources(step)
		r.view.Steps[idx].RequestID = result.RequestID
		r.view.Steps[idx].Revision = definition.Revision
		r.stack = append(r.stack, child)
		return true
	}
	result := h.Invoke(Leaf{Sources: frame.sources(step), Command: step.Command, Parent: frame.requestID, Root: r.view.RequestID, ID: step.ID, Index: frame.index, Arguments: raw})
	r.view.Steps[idx].RequestID = result.RequestID
	r.view.Steps[idx].Effect = hasEffects(r.replay != NoReplay, result)
	if result.Status == "rejected" {
		r.view.Steps[idx].Status = result.Status
		r.view.Steps[idx].Error = cmdkernel.CloneError(result.Error)
		r.Stop(h, "failed", result.Error)
		return false
	}
	found, pending := h.Await(result.RequestID)
	if !found {
		r.Stop(h, "failed", &cmdkernel.Error{Code: "execution_missing", Message: "step execution was not retained"})
		return false
	}
	r.waitingIndex = idx
	return !pending
}
