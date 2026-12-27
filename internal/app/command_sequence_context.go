package app

// Cross-feature coordination. Check that the selected repository and page still match the
// invocation.

import (
	"encoding/json"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/sequence"
	"xggit/internal/feature/workspace"
)

func (a *App) sequenceLeafOwner(r *commandSequenceRun, def commandDefinition, values map[string]json.RawMessage) (*session, *page, error) {
	// Resolve only ownership fields here. A parameter with the same
	// spelling can have different types in two registered command schemas.
	var target struct {
		Panel string `json:"panel"`
		Scope string `json:"scope"`
		Kind  string `json:"kind"`
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return nil, nil, err
	}
	if err := json.Unmarshal(raw, &target); err != nil {
		return nil, nil, err
	}
	pageScoped := commandNeedsPage(def, commandInput{Panel: target.Panel, Scope: target.Scope, Kind: target.Kind})
	if !def.repository && !pageScoped {
		return nil, nil, nil
	}
	owner, p := r.owner, r.page
	text := func(k string) string { var s string; _ = json.Unmarshal(values[k], &s); return s }
	repository, pageID := text("repository"), text("page")
	if repository != "" || pageID != "" {
		owner, p = nil, nil
		matches := 0
		for candidate, source := range r.sources {
			if repository != "" && !a.catalogSessionMatches(candidate, repository) {
				continue
			}
			if pageID == "" {
				owner, p = candidate, source.page
				if candidate == r.owner {
					p = r.page
				}
				matches++
				continue
			}
			for q := range r.pages {
				if q.id == pageID && candidate.pages.Contains(q) {
					owner, p = candidate, q
					matches++
				}
			}
		}
		if matches > 1 {
			return nil, nil, fmt.Errorf("组合目标不唯一，请指定页面")
		}
	}
	if owner == nil || p == nil {
		return nil, nil, fmt.Errorf("组合的仓库或页面上下文不可用")
	}
	source := r.sources[owner]
	if source == nil || !a.sessions.Contains(owner) || source.epoch != owner.commandEpoch || owner.unavailable.Present() {
		return nil, nil, fmt.Errorf("组合的仓库或页面上下文已变化")
	}
	found := false
	for _, q := range owner.pages.All() {
		found = found || q == p
	}

	if !found || r.pages[p] != p.commandInstance {
		return nil, nil, fmt.Errorf("组合的仓库或页面上下文已变化")
	}
	fields := map[string]bool{}
	for _, param := range def.Parameters {
		fields[param.Name] = true
	}
	if fields["repository"] && repository == "" {
		values["repository"], _ = sequence.JSON(a.repositoryCommandKey(owner))
	}
	if fields["page"] && pageID == "" {
		values["page"], _ = sequence.JSON(p.id)
	}
	if (!fields["repository"] || pageScoped && !fields["page"]) && (a.current() != owner || owner.current() != p && !(r.plan.replay != nil && !pageScoped)) {
		return nil, nil, fmt.Errorf("组合的当前页面已切换，请显式指定目标")
	}
	return owner, p, nil
}

// Only actual domain publications supply these optional outputs. Queries and
// commands without a corresponding publication leave them empty.
func sequenceOutputs(result cmdexec.Result) map[string]string {
	out := map[string]string{"requestId": result.RequestID, "commandId": result.CommandID, "status": result.Status, "actionId": result.ActionID}
	for _, effect := range sequenceEffects(result) {
		t := effect.After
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
		if feature.LifecycleFact.In(t) != nil {
			if feature.LifecycleFact.In(t).PageID != "" {
				out["page"] = feature.LifecycleFact.In(t).PageID
			}
			if feature.LifecycleFact.In(t).Repository != "" {
				out["repository"] = feature.LifecycleFact.In(t).Repository
			}
		}
		if workspace.WorkspaceFact.In(t) != nil {
			out["repository"], out["page"] = workspace.WorkspaceFact.In(t).ActiveRepository, workspace.WorkspaceFact.In(t).ActivePage
		}
		if t.CursorOID != "" {
			out["commit"] = t.CursorOID
		} else if len(t.ObjectIDs) == 1 {
			out["commit"] = t.ObjectIDs[0]
		}
	}
	return out
}

// Capture context at actual publication, before unrelated UI input can run.
func (a *App) captureSequenceContext(r *commandSequenceRun, receipt cmdkernel.Receipt, request cmdexec.Result) {
	if r.stopped {
		return
	}
	// Inverse groups count only actual stack movement. A failed body read is
	// still an inspectable child receipt, not a partially applied inverse.
	if sequenceStepHasEffects(r, cmdexec.Result{Receipts: []cmdkernel.Receipt{receipt}}) {
		markSequenceStepEffect(&r.view, request)
		for _, frame := range r.stack {
			frame.effect = true
			token := receipt.CommittedToken
			frame.execution.Result.CommittedToken = &token
			frame.execution.Result.AfterToken = token
		}
	}
	for _, effect := range receipt.Effects {
		t := effect.After
		repository, pageID := t.Owner.RepoIdentity, t.DestinationPageID
		if feature.LifecycleFact.In(t) != nil {
			if feature.LifecycleFact.In(t).PageID != "" {
				pageID = feature.LifecycleFact.In(t).PageID
			}
			if feature.LifecycleFact.In(t).Repository != "" {
				repository = feature.LifecycleFact.In(t).Repository
			}
		}
		explicitWorkspace := workspace.WorkspaceFact.In(t) != nil && workspace.WorkspaceFact.In(t).ActivePage != "" && workspace.WorkspaceFact.In(t).RepositoryOpen
		if explicitWorkspace {
			repository, pageID = workspace.WorkspaceFact.In(t).ActiveRepository, workspace.WorkspaceFact.In(t).ActivePage
		}
		if pageID == "" {
			continue
		}
		for owner := range r.sources {
			if repository != "" && !a.catalogSessionMatches(owner, repository) {
				continue
			}
			for _, p := range owner.pages.All() {
				if p.id == pageID {
					a.historyOwnerGuard(owner, p)
					r.pages[p] = p.commandInstance
					if explicitWorkspace || t.DestinationPageID != "" || effect.Kind == "page.created" || effect.Kind == "tag.page.created" {
						r.owner, r.page, r.pageInstance = owner, p, p.commandInstance
					}
				}
			}
		}
	}
}

// Original leaf identity handles both synchronous publication (before the
// scheduler can retain r.active) and asynchronous results. No completion count,
// status or receipt is invented by this bounded summary update.
func markSequenceStepEffect(r *UISequenceRun, request cmdexec.Result) {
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

func sequenceEffects(result cmdexec.Result) []cmdkernel.Effect {
	effects := []cmdkernel.Effect{}
	for _, receipt := range result.Receipts {
		effects = append(effects, receipt.Effects...)
	}
	return effects
}
