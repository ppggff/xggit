package app

// Cross-feature coordination. Validate closure targets, preserve their readings and retire
// the affected sessions together.

import (
	"fmt"
	"slices"
	"xggit/internal/feature/workspace"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
)

type catalogClosureIntent struct {
	change  *catalog.Archiving
	targets []*session
}
type catalogClosureResult struct {
	EntryID      string `json:"entryId"`
	SourceID     string `json:"sourceId"`
	CatalogSaved bool   `json:"catalogSaved"`
	Archived     bool   `json:"archived"`
	Closed       int    `json:"closed"`
}

func catalogClosureCommand(id string) bool {
	switch id {
	case catalog.CloseCommand, catalog.RemoveCommand, catalog.RestoreCommand:
		return true
	}
	return false
}

func (a *App) catalogClosureTargets(change *catalog.Archiving) []*session {
	var out []*session
	for _, s := range a.sessions.All() {
		if ref, ok := a.catalogRefForSession(s); ok && change.Closes(ref) {
			out = append(out, s)
		}
	}
	return out
}

func (h catalogHost) Sessions() catalog.Sessions { return h }
func (h catalogHost) Archive(change *catalog.Archiving) (feature.Intent[catalog.Host], error) {
	v, err := h.a.prepareCatalogClosure(change)
	if err != nil {
		return nil, err
	}
	return coordinateAuxiliary[catalog.Host](h.a, v), nil
}
func (a *App) prepareCatalogClosure(change *catalog.Archiving) (*auxiliaryIntent, error) {
	v := &catalogClosureIntent{change: change, targets: a.catalogClosureTargets(change)}
	if len(v.targets) > 0 && (a.resume == nil || a.resume.blocked || a.resume.store == nil) {
		return nil, fmt.Errorf("会话状态存储不可用，当前窗口已保留")
	}
	if current := a.current(); current != nil && slices.Contains(v.targets, current) {
		if err := a.handoffCollaborationInput(current, current.current()); err != nil {
			return nil, err
		}
	}
	before, after := change.Targets()
	return &auxiliaryIntent{catalogClosure: v, before: before, after: after}, nil
}
func (a *App) validateCatalogClosure(v *catalogClosureIntent) error {
	if err := v.change.Valid(a.catalogHost()); err != nil {
		return err
	}
	if !slices.Equal(a.catalogClosureTargets(v.change), v.targets) {
		return fmt.Errorf("仓库会话已变化，请重新查询")
	}
	return nil
}
func (a *App) applyCatalogClosure(e *cmdexec.Execution, v *catalogClosureIntent) error {
	if err := a.validateCatalogClosure(v); err != nil {
		return err
	}
	ref := v.change.Reference()
	outcome := catalogClosureResult{EntryID: ref.EntryID, SourceID: ref.SourceID, Archived: v.change.Archived()}
	e.Result.Data = outcome
	// Preserve the open reading before any durable archive decision. Snapshot
	// preparation itself has no business publication or preference-mirror write.
	if len(v.targets) > 0 {
		if err := a.checkpoint(true); err != nil {
			return a.catalogClosureFailure(e, "workspace_save_failed", err)
		}
	}
	saved, archived, err := v.change.Save()
	if err != nil {
		return a.catalogClosureFailure(e, "catalog_save_failed", err)
	}
	if saved.Wrote {
		if err := e.Kernel.Commit(cmdkernel.Guard{}, saved.Effects, func() cmdkernel.StateToken {
			saved.Install(a.catalogHost())
			a.invalidateNavigator()
			return a.uiStateToken()
		}); err != nil {
			return err
		}
		outcome.CatalogSaved, outcome.Archived = true, archived
		e.Result.Data = outcome
	}
	if len(v.targets) == 0 {
		return nil
	}
	// Build after our own catalog publication, so reading/sequence checkpoints
	// include the real saved prefix. No unrelated user operation is created.
	plan, err := a.prepareCatalogClosingSnapshot(v.targets)
	if err != nil {
		return a.catalogClosureFailure(e, "workspace_save_failed", err)
	}
	if err = a.persistCatalogClosingSnapshot(plan); err != nil {
		code := "workspace_save_failed"
		if failure, ok := err.(*configurationWriteError); ok {
			code = failure.code
		}
		return a.catalogClosureFailure(e, code, err)
	}
	effects := make([]cmdkernel.Effect, 0, len(plan.closed))
	for _, s := range plan.closed {
		ref, ok := a.catalogRefForSession(s)
		if !ok {
			return a.catalogClosureFailure(e, "invalid_target", fmt.Errorf("仓库来源已变化"))
		}
		b := a.lifecycleValue(s, s.current(), s.repo, "open")
		b.Operation = v.change.Command()
		b.SourceID = ref.SourceID
		z := b
		z.Phase = "closed"
		z.PageID, z.PageKind = "", ""
		before := cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&b), workspace.WorkspaceFact.Of(a.workspaceTabs(nil).value(a, s, s.current()))}}
		after := cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&z), workspace.WorkspaceFact.Of(plan.tabs.value(a, s, s.current()))}}
		effects = append(effects, cmdkernel.Effect{Kind: "repository.closed", Before: before, After: after})
	}

	previous := a.current()
	successor := plan.tabs.repositories.Current()
	if previous != successor && successor != nil {
		b := feature.LifecycleSummary{Phase: "open"}
		if previous != nil {
			b = a.lifecycleValue(previous, previous.current(), previous.repo, "open")
		}
		z := a.lifecycleValue(successor, successor.current(), successor.repo, "activated")
		b.Operation, z.Operation = v.change.Command(), v.change.Command()
		effects = append(effects, cmdkernel.Effect{Kind: "repository.activated", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&b)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&z)}}})
	}
	if err = e.Kernel.Commit(cmdkernel.Guard{}, effects, func() cmdkernel.StateToken { a.installCatalogClosingSnapshot(plan); return a.uiStateToken() }); err != nil {
		return err
	}
	releaseCatalogClosedSessions(plan)
	outcome.Closed = len(plan.closed)
	e.Result.Data = outcome
	return nil
}
func (a *App) catalogClosureFailure(e *cmdexec.Execution, code string, err error) error {
	if outcome, ok := e.Result.Data.(catalogClosureResult); ok && outcome.CatalogSaved && outcome.Closed == 0 {
		err = fmt.Errorf("%s%w", a.tr("仓库目录已保存，关闭尚未完成："), err)
	}
	e.Fail(code, err.Error())
	return err
}
