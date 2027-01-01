package app

// Cross-feature coordination. Validate a catalog write against the current source and
// coordinate its reload or failure.

import (
	"context"
	"errors"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// catalogWriteIntent is a command that saves a repository in the catalog. The
// catalog knows how; what follows is opening the repository, or reading its open
// pages again with another program.
type catalogWriteIntent struct {
	saving            *catalog.Saving
	opens             bool // once it is saved
	firstGeneration   uint64
	defaultExecutor   gitread.Executor
	validationBinding *gitread.Binding
	foreground        *session
	origin            *page
	window            catalog.Showing
	focusCanceled     bool
	reloads           []*catalogReloadTarget
	result            catalogWriteResult
}

type catalogWriteResult = catalog.WriteResult

func (h catalogHost) SaveCatalogEntry(change *catalog.Saving, open bool) (feature.Intent[catalog.Host], error) {
	v, err := h.a.resolveCatalogWrite(change, open)
	if err != nil {
		return nil, err
	}
	return coordinateRead[catalog.Host](h.a, v), nil
}

func (a *App) resolveCatalogWrite(change *catalog.Saving, open bool) (*readLifecycleIntent, error) {
	id := change.Command()
	v := &catalogWriteIntent{saving: change, opens: open, firstGeneration: a.catalog.Slot().Seq + 1, foreground: a.current(), window: a.catalog.Showing()}
	if v.foreground != nil {
		v.origin = v.foreground.current()
	}
	if change.Verifies() {
		reloads, err := a.catalogReloads(change.Reference())
		if err != nil {
			return nil, err
		}
		v.reloads = reloads
	}
	plan, err := change.Plan(len(v.reloads), a.win != nil || a.uiPost != nil, a.gitExecutor)
	if err != nil {
		return nil, err
	}
	v.result, v.defaultExecutor = plan.Result, plan.Default
	if plan.Verify {
		v.validationBinding, err = a.bindingForTask(plan.Validation)
		if err != nil {
			return nil, err
		}
	}
	return &readLifecycleIntent{operation: (*App).applyCatalogWrite, id: id, route: id, application: true, location: plan.State.Location, catalogWrite: v, state: plan.State}, nil
}

// catalogReloads are the open pages that show a source.
func (a *App) catalogReloads(ref repocatalog.Reference) ([]*catalogReloadTarget, error) {
	return catalog.Reloads(a.catalogSessions(), ref, (*session).current, func(s *session, p *page) *catalogReloadTarget {
		return &catalogReloadTarget{owner: s, page: p, guard: a.historyOwnerGuard(s, p), selection: p.timeline.Selected().Revision(), queryKey: cmdkernel.Key(p.timeline.Query())}
	})
}

func (a *App) catalogWriteValid(v *catalogWriteIntent) error {
	return catalog.CheckWrite(v.saving, a.catalogHost(), v.reloads, func(t *catalogReloadTarget) bool { return t.owner.undoRun.progress.Busy() })
}

func (a *App) publishCatalogWrite(e *cmdexec.Execution) error {
	v := lifecycleOf(e).catalogWrite
	if err := a.catalogWriteValid(v); err != nil {
		return err
	}
	// The guards are those of the catalog before the save.
	commit, guard := e.Kernel.Commit, lifecycleOf(e).guard
	if task := a.commands.activeTask; task != nil && task.Execution == e {
		commit, guard = task.Kernel.Commit, a.typedTaskGuard(e, task.Slot, task.Generation)
	}
	h := a.catalogHost()
	if err := v.saving.WriteStages().BeforeWrite(e); err != nil {
		return err
	}
	saved, err := v.saving.Save(h)
	if err != nil {
		return failCatalogWrite(e, err)
	}
	swap := func() cmdkernel.StateToken {
		untouched := a.catalog.Untouched(v.window)
		saved.Install(h)
		if untouched {
			v.window = a.catalog.Showing()
		}
		ref := v.saving.Reference()
		v.result.EntryID, v.result.SourceID, v.result.CatalogChanged = ref.EntryID, ref.SourceID, saved.Wrote
		e.Result.Data = v.result
		a.syncCatalogNames()
		return a.uiStateToken()
	}
	if len(saved.Effects) == 0 {
		swap()
		return nil
	}
	return commit(guard, saved.Effects, swap)
}

// failCatalogWrite tells apart that the catalog could not be written.
func failCatalogWrite(e *cmdexec.Execution, err error) error {
	var write *catalog.WriteError
	if errors.As(err, &write) {
		e.Fail("catalog_save_failed", err.Error())
	}
	return err
}

func (a *App) catalogWriteTaskGuard(v *catalogWriteIntent, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	if a.catalogWriteValid(v) != nil {
		return pages.InvalidGuard()
	}
	if v.saving.Saved() {
		return cmdkernel.Guard{}
	}
	if j != a.catalog.Slot() || generation != v.firstGeneration {
		return pages.InvalidGuard()
	}
	return v.saving.Guard(generation)
}

func (a *App) applyCatalogWrite(e *cmdexec.Execution) error {
	v := lifecycleOf(e).catalogWrite
	if err := a.catalogWriteValid(v); err != nil {
		return err
	}
	e.Result.Data = v.result
	saving := v.saving
	if !saving.Verifies() {
		return a.publishCatalogWrite(e)
	}
	a.catalog.Verifying(saving.FromWindow())
	location, expected := saving.Location(), saving.Expected()
	a.runTask(e, a.commands.activeTask, a.catalog.Slot(), location, "catalog-validate", taskResources{executor: saving.Executor(), binding: v.validationBinding, sourceID: saving.Reference().SourceID}, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		r, err := gitread.Open(ctx, location)
		if err != nil {
			return nil, err
		}
		if expected != "" && r.Identity() != expected {
			return nil, catalog.ErrMoved
		}
		return func() {
			before, after := lifecycleOf(e).state, a.lifecycleValue(nil, nil, r, "validated")
			if !a.publishReadLifecycle(e, "repository.validated", before, after, func() {
				v.result.Validated = true
				e.Result.Data = v.result
			}) {
				return
			}
			err := saving.Observed(catalog.Discovery(r))
			if err == nil {
				err = a.publishCatalogWrite(e)
			}
			if err == nil {
				err = a.continueCatalogWrite(e)
			}
			if err != nil {
				a.commandContentFailure(err)
			}
		}, nil
	})
	return nil
}

// continueCatalogWrite reads the source as it has been saved, which can differ
// from what was read to verify it.
func (a *App) continueCatalogWrite(e *cmdexec.Execution) error {
	v := lifecycleOf(e).catalogWrite
	next, err := v.saving.AfterWrite(a.catalogHost(), v.opens, len(v.reloads), v.defaultExecutor)
	if err != nil {
		return err
	}
	if next.Open != nil {
		activation, binding, err := a.prepareCatalogActivation(*next.Open, &v.defaultExecutor)
		if err != nil {
			return err
		}
		activation.foreground, activation.origin = v.foreground, v.origin
		activation.window = v.window
		activation.focusCanceled = v.focusCanceled
		lifecycleOf(e).catalogActivation, lifecycleOf(e).binding = activation, binding
		return a.applyCatalogActivation(e)
	}
	if !next.Reload {
		return nil
	}
	binding := v.validationBinding
	if binding == nil || !next.Reuses(binding.Executor()) {
		binding, err = a.bindingForTask(next.Executor)
		if err != nil {
			return err
		}
	}
	return a.startCatalogReload(e, &catalogReloadIntent{route: next.Route, targets: v.reloads}, binding)
}

func (a *App) coordinateCatalogWrite(e *cmdexec.Execution) {
	if lifecycleOf(e) == nil || lifecycleOf(e).catalogWrite == nil {
		return
	}
	v := lifecycleOf(e).catalogWrite
	if reading := lifecycleOf(e).catalogReload; reading != nil {
		v.result.Reloaded = reading.completed
	}
	if activation := lifecycleOf(e).catalogActivation; activation != nil {
		v.result = v.result.WithActivation(activation.installed, activation.ready, e.Kernel.Result.Receipts)
	}
	e.Result.Data = v.result
}
