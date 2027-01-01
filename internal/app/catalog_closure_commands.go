package app

// Cross-feature coordination. Validate closure targets, preserve their readings and retire
// the affected sessions together.

import (
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
)

type catalogClosureIntent struct {
	change  *catalog.Archiving
	targets []*session
}
type catalogClosureResult = catalog.ClosureResult

func (a *App) catalogClosureTargets(change *catalog.Archiving) []*session {
	return a.catalogSessions().ClosureTargets(change)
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
	return a.catalogSessions().ValidateClosure(a.catalogHost(), v.change, v.targets)
}
func (a *App) applyCatalogClosure(e *cmdexec.Execution, v *catalogClosureIntent) error {
	if err := a.validateCatalogClosure(v); err != nil {
		return err
	}
	if err := v.change.WriteStages().BeforeWrite(e); err != nil {
		return err
	}
	outcome := v.change.Result()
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
		outcome = outcome.AfterSave(archived)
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
	effects, err := a.catalogSessions().ClosingEffects(v.change, plan.closed, a.current(), plan.tabs.repositories.Current(),
		func(s *session, phase string) feature.LifecycleSummary {
			return a.lifecycleValue(s, s.current(), s.repo, phase)
		},
		func(s *session) (cmdkernel.FactValue, cmdkernel.FactValue) {
			before := feature.WorkspaceFact.Of(a.workspaceTabs(nil).value(a, s, s.current()))
			after := feature.WorkspaceFact.Of(plan.tabs.value(a, s, s.current()))
			return before, after
		})
	if err != nil {
		return a.catalogClosureFailure(e, "invalid_target", err)
	}
	if err = e.Kernel.Commit(cmdkernel.Guard{}, effects, func() cmdkernel.StateToken { a.installCatalogClosingSnapshot(plan); return a.uiStateToken() }); err != nil {
		return err
	}
	releaseCatalogClosedSessions(plan)
	e.Result.Data = outcome.AfterClosing(len(plan.closed))
	return nil
}
func (a *App) catalogClosureFailure(e *cmdexec.Execution, code string, err error) error {
	if outcome, ok := e.Result.Data.(catalogClosureResult); ok && outcome.CatalogSaved && outcome.Closed == 0 {
		err = fmt.Errorf("%s%w", a.tr("仓库目录已保存，关闭尚未完成："), err)
	}
	e.Fail(code, err.Error())
	return err
}
