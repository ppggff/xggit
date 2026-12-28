package app

// Cross-feature coordination. Commit a verified source binding and hand its reading plan to
// the workspace.

import (
	"context"
	"fmt"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/workspace"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

func (h catalogHost) RebindCatalogSource(change *catalog.Rebinding) (feature.Intent[catalog.Host], error) {
	id := change.Command()
	v, err := h.a.resolveCatalogSource(change)
	if err != nil {
		return nil, err
	}
	location := v.change.Location()
	work := &readLifecycleIntent{operation: (*App).applyCatalogSource, id: id, route: id, application: true, location: location, binding: v.binding, catalogSource: v, state: feature.LifecycleSummary{Operation: id, Phase: "prepared", SourceID: v.change.Reference().SourceID, Location: location, Repository: v.change.Expected()}}
	return coordinateRead[catalog.Host](h.a, work), nil
}

func (a *App) catalogSourceTaskGuard(v *catalogSourceIntent, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	if a.catalogSourceValid(v) != nil || j != a.catalog.Slot() || generation != v.firstGeneration {
		return pages.InvalidGuard()
	}
	return v.change.Guard(generation)
}

func (a *App) applyCatalogSource(e *cmdexec.Execution) error {
	v := lifecycleOf(e).catalogSource
	if err := a.catalogSourceValid(v); err != nil {
		return err
	}
	a.catalog.Verifying(v.change.FromWindow())
	e.Result.Data = v.result
	location, expected := v.change.Location(), v.change.Expected()
	a.runTask(e, a.commands.activeTask, a.catalog.Slot(), location, "catalog-source-validate", taskResources{executor: v.binding.Executor(), binding: v.binding, sourceID: v.change.Reference().SourceID}, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		prepared, err := historyread.Discover(ctx, location, expected)
		if err != nil {
			return func() { e.Fail("source_validation_failed", err.Error()) }, err
		}
		return func() {
			if err := a.acceptCatalogSource(e, prepared); err != nil {
				a.commandContentFailure(err)
			}
		}, nil
	})
	return nil
}

func (a *App) acceptCatalogSource(e *cmdexec.Execution, prepared historyread.Repository) error {
	v := lifecycleOf(e).catalogSource
	if err := a.catalogSourceValid(v); err != nil {
		return err
	}
	before, after := lifecycleOf(e).state, a.lifecycleValue(nil, nil, prepared.Repo, "validated")
	after.References, after.Worktrees, after.Stashes = len(prepared.Refs), len(prepared.Worktrees), len(prepared.Stashes)
	if !a.publishReadLifecycle(e, "repository.validated", before, after, func() {
		v.result.Validated = true
		e.Result.Data = v.result
	}) {
		return cmdkernel.ErrClosed
	}
	ref, err := v.change.Observed(catalogFound(prepared.Repo))
	if err != nil {
		return err
	}
	// Capture before constructing the durable scene, not after saving the
	// source choice. Every open owner is either reused/reloaded or retired.
	if !v.change.Archived() {
		for _, owner := range v.owners {
			if !a.allowCommentPublication(owner.owner, owner.owner.current()) {
				return fmt.Errorf("评论输入尚未交接，来源选择未保存")
			}
		}
	}
	p, err := a.prepareCatalogSourceInstallation(v, prepared, ref)
	if err != nil {
		return err
	}
	if p.target != nil {
		if err := a.checkpoint(true); err != nil {
			e.Fail("workspace_save_failed", err.Error())
			return err
		}
		v.result.PreviousSnapshotSaved = true
		e.Result.Data = v.result
		settings := a.prefs
		settings.OpenSessions, settings.ActiveRepo = nil, ""
		if err := a.persistPrefs(settings); err != nil {
			e.Fail("settings_save_failed", err.Error())
			return err
		}
	}
	if err := a.publishCatalogSourceBinding(e); err != nil {
		return err
	}
	if err := a.prepareCatalogSourcePanel(v, p); err != nil {
		return err
	}
	if p.target != nil {
		if err := a.resume.store.Save(p.data); err != nil {
			e.Fail("workspace_save_failed", "来源选择已保存，页面现场保存失败："+err.Error())
			return err
		}
		a.resume.confirmWorkspaceSave()
		v.result.SnapshotSaved = true
		e.Result.Data = v.result
	}
	return a.installCatalogSource(e, p)
}

func (a *App) publishCatalogSourceBinding(e *cmdexec.Execution) error {
	v, task := lifecycleOf(e).catalogSource, a.commands.activeTask
	if task == nil || task.Execution != e || task.Slot != a.catalog.Slot() {
		return fmt.Errorf("缺少来源验证任务合同")
	}
	if err := a.catalogSourceValid(v); err != nil {
		return err
	}
	g := a.catalogSourceTaskGuard(v, task.Slot, task.Generation)
	saved, err := v.change.Save()
	if err != nil {
		return failCatalogWrite(e, err)
	}
	swap := func() cmdkernel.StateToken {
		saved.Install(a.catalogHost())
		v.result.SourceID, v.result.CatalogSaved = v.change.Reference().SourceID, saved.Wrote
		e.Result.Data = v.result
		a.syncCatalogNames()
		return a.uiStateToken()
	}
	if len(saved.Effects) == 0 {
		swap()
		return nil
	}
	return task.Kernel.Commit(g, saved.Effects, swap)
}

func (a *App) prepareCatalogSourcePanel(v *catalogSourceIntent, p *catalogSourceInstallation) error {
	p.window = v.change.Settled(a.catalogHost())
	if p.target == nil {
		return nil
	}
	renames := p.window.Save(&p.state.Panels.Catalog)
	p.state.Focus = workspace.RenameRecord(p.state.Inputs, p.state.Focus, renames)
	var err error
	p.data, err = p.state.marshalSnapshot(len(p.data))
	return err
}

func (a *App) installCatalogSource(e *cmdexec.Execution, p *catalogSourceInstallation) error {
	v := lifecycleOf(e).catalogSource
	if err := a.catalogSourceValid(v); err != nil {
		return err
	}
	task := a.commands.activeTask
	if task == nil || task.Execution != e || task.Slot != a.catalog.Slot() || p == nil {
		return fmt.Errorf("缺少来源快照安装任务合同")
	}
	route, err := a.catalog.RouteTo(v.change.Reference())
	if p.target != nil && err != nil {
		return err
	}
	effects := []cmdkernel.Effect{}
	kind := ""
	if p.target != nil {
		prior := v.owners[0].owner
		for _, original := range v.owners {
			if original.owner == v.foreground {
				prior = original.owner
			}
		}
		kind = "repository.reconfigured"
		if p.reused {
			prior = p.target
			kind = "repository.reloaded"
			if prior.repo.Location() != p.runtime.repo.Location() {
				kind = "repository.worktree.applied"
			}
		}
		b, z := a.lifecycleValue(prior, prior.current(), prior.repo, "open"), a.lifecycleValue(p.target, p.page, p.runtime.repo, "installed")
		z.SourceID = v.change.Reference().SourceID
		z.References, z.Worktrees, z.Stashes = len(p.runtime.refs), len(p.runtime.worktrees), len(p.runtime.stashes)
		effects = append(effects, cmdkernel.Effect{Kind: kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&b)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&z)}}})
		for _, old := range p.retired {
			before := a.lifecycleValue(old, old.current(), old.repo, "open")
			after := before
			after.Phase = "closed"
			effects = append(effects, cmdkernel.Effect{Kind: "repository.closed", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after)}}})
		}
		if p.reused {
			for _, j := range []*cmdexec.Slot{p.page.primaryReadSlot(), p.page.detailReadSlot(), p.page.fileReadSlot(), p.page.treeReadSlot(), p.page.searchReadSlot()} {
				j.Stop()
			}
		}
	}
	effects = append(effects, p.window.Effects()...)
	swap := func() cmdkernel.StateToken {
		if p.target != nil {
			if p.reused {
				p.target.acceptSource(p.runtime)
				p.target.installSourcePages(p.runtime.pages.Snapshot(), p.runtime.pages.Index(), p.runtime.workPages)
				p.target.updateWorktreeRepository(p.runtime.repo)
			}
			a.installRepositoryOrder(p.kept, p.kept[p.selected])
			a.sourceReadings = p.state.SourceReadings
			a.installOpenReadings(p.state.Sessions, p.state.ActiveRepo)
			if p.page.repo.Location() == p.runtime.repo.Location() {
				p.page.bindPageRepository(p.runtime.repo)
			}
			p.page.awaitRestore(&p.reading)
			p.page.installPendingDetail(p.page.detail.ExpectSelection(false))
			v.owner, v.page, v.installed = p.target, p.page, true
			v.navigation = kind != "repository.reloaded"
			v.result.Installed, v.result.ReusedSession, v.result.Retired = true, p.reused, len(p.retired)
			reading := &catalogReloadTarget{owner: p.target, page: p.page, guard: a.historyOwnerGuard(p.target, p.page), prepared: true, emptySearch: p.page.Kind() == pagekind.Search && !p.reading.savedSearch.ShouldRestore(p.reading.Inputs != nil)}
			lifecycleOf(e).catalogReload = &catalogReloadIntent{route: route, targets: []*catalogReloadTarget{reading}}
			a.clearFileCache()
			a.invalidateNavigator()
		}
		p.window.Install(a.catalogHost())
		e.Result.Data = v.result
		a.syncCatalogNames()
		return a.uiStateToken()
	}
	if len(effects) > 0 {
		if err := task.Kernel.Commit(task.Kernel.Guard, effects, swap); err != nil {
			return err
		}
	} else {
		swap()
	}
	for _, old := range p.retired {
		old.stop()
	}
	if p.target == nil {
		return nil
	}
	a.bindCommandRepository(p.target)
	reading := lifecycleOf(e).catalogReload
	return a.beginCatalogReloadReading(e, reading, reading.targets[0])
}

func (a *App) coordinateCatalogSource(e *cmdexec.Execution) {
	if lifecycleOf(e) == nil || lifecycleOf(e).catalogSource == nil {
		return
	}
	v := lifecycleOf(e).catalogSource
	if reading := lifecycleOf(e).catalogReload; reading != nil {
		v.result.ReadingReady = len(reading.targets) > 0 && reading.completed == len(reading.targets)
	}
	e.Result.Data = v.result
}
