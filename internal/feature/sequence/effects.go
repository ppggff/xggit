package sequence

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Report the last actual destination. A later body, panel or selection
// receipt can add other outputs without redirecting a binding to its owner.
func outputs(result cmdexec.Result) map[string]string {
	out := map[string]string{"requestId": result.RequestID, "commandId": result.CommandID, "status": result.Status, "actionId": result.ActionID}
	var page feature.PageResult
	for _, receipt := range result.Receipts {
		for _, effect := range receipt.Effects {
			next := feature.PublishedPage(effect)
			if next.Handoff || next.Workspace || !page.Handoff && !page.Workspace && next.Address != (cmdkernel.Owner{}) {
				page = next
			}
			writeOutputs(out, effect.After)
		}
	}
	if page.Workspace || page.Address.PageID != "" {
		out["page"] = page.Address.PageID
	}
	if page.Workspace || page.Address.RepoIdentity != "" {
		out["repository"] = page.Address.RepoIdentity
	}
	return out
}

func writeOutputs(out map[string]string, t cmdkernel.Target) {
	if t.Path != "" {
		out["path"] = t.Path
	}
	if t.CursorOID != "" {
		out["commit"] = t.CursorOID
	} else if len(t.ObjectIDs) == 1 {
		out["commit"] = t.ObjectIDs[0]
	}
}

// MarkPaired updates only the detached summary prepared by a paired
// checkpoint. It does not advance, complete or replay a live step.
func MarkPaired(runs []Run, request cmdexec.Result) {
	if request.RootRequestID == "" {
		return
	}
	for i := range runs {
		markStepEffect(&runs[i], request)
	}
}

// Original leaf identity handles both synchronous publication (before the
// scheduler can retain r.active) and asynchronous results. No completion count,
// status or receipt is invented by this bounded summary update.
func markStepEffect(r *Run, request cmdexec.Result) {
	if request.RootRequestID == "" || r.RequestID != request.RootRequestID {
		return
	}
	r.HasEffects = true
	parent := request.ParentRequestID
	for j := range r.Steps {
		step := &r.Steps[j]
		if step.StepID == request.StepID && step.ParentID == parent {
			step.Effect, step.RequestID = true, request.RequestID
			break
		}
	}
	for range len(r.Steps) {
		if parent == r.RequestID || parent == "" {
			break
		}
		found := false
		for j := range r.Steps {
			step := &r.Steps[j]
			if step.RequestID == parent {
				step.Effect, parent, found = true, step.ParentID, true
				break
			}
		}
		if !found {
			break
		}
	}
}

func hasEffects(inverse bool, result cmdexec.Result) bool {
	if inverse {
		for _, receipt := range result.Receipts {
			for _, effect := range receipt.Effects {
				if effect.Kind == "undo.applied" || effect.Kind == "redo.applied" {
					return true
				}
			}
		}
		return false
	}
	return len(result.Receipts) > 0 || result.CommittedToken != nil
}
