package sequence

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// WorkspaceChange is the only additional fact supplied by the workspace
// owner. A present fact can explicitly clear an earlier page or repository.
type WorkspaceChange struct {
	Present, Open    bool
	Repository, Page string
}

type WorkspaceOf func(cmdkernel.Target) WorkspaceChange

func outputs(result cmdexec.Result, workspace WorkspaceOf) map[string]string {
	out := map[string]string{"requestId": result.RequestID, "commandId": result.CommandID, "status": result.Status, "actionId": result.ActionID}
	for _, receipt := range result.Receipts {
		for _, effect := range receipt.Effects {
			writeOutputs(out, effect.After, workspace)
		}
	}
	return out
}
func writeOutputs(out map[string]string, t cmdkernel.Target, workspace WorkspaceOf) {
	if t.Owner.RepoIdentity != "" {
		out["repository"] = t.Owner.RepoIdentity
	}
	if t.Owner.PageID != "" {
		out["page"] = t.Owner.PageID
	}
	if t.DestinationPageID != "" {
		out["page"] = t.DestinationPageID
	}
	if t.Path != "" {
		out["path"] = t.Path
	}
	if l := feature.LifecycleFact.In(t); l != nil {
		if l.PageID != "" {
			out["page"] = l.PageID
		}
		if l.Repository != "" {
			out["repository"] = l.Repository
		}
	}
	if w := workspace(t); w.Present {
		out["repository"], out["page"] = w.Repository, w.Page
	}
	if t.CursorOID != "" {
		out["commit"] = t.CursorOID
	} else if len(t.ObjectIDs) == 1 {
		out["commit"] = t.ObjectIDs[0]
	}
}

type Destination struct {
	Repository, Page string
	ChangeOwner      bool
}

func DestinationOf(effect cmdkernel.Effect, workspace WorkspaceChange) Destination {
	t := effect.After
	d := Destination{Repository: t.Owner.RepoIdentity, Page: t.DestinationPageID, ChangeOwner: t.DestinationPageID != "" || effect.Kind == "page.created" || effect.Kind == "tag.page.created"}
	if l := feature.LifecycleFact.In(t); l != nil {
		if l.PageID != "" {
			d.Page = l.PageID
		}
		if l.Repository != "" {
			d.Repository = l.Repository
		}
	}
	if workspace.Present && workspace.Open && workspace.Page != "" {
		d.Repository, d.Page, d.ChangeOwner = workspace.Repository, workspace.Page, true
	}
	return d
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
