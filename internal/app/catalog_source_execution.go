package app

import (
	"context"
	"fmt"

	"xggit/internal/catalogstate"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
)

func (a *App) resolveCatalogSourceLifecycle(id string, args cmdexec.Args) (*readLifecycleIntent, error) {
	v, err := a.resolveCatalogSource(id, args)
	if err != nil {
		return nil, err
	}
	return &readLifecycleIntent{id: id, route: id, args: v.args, application: true, location: v.location, binding: v.binding, catalogSource: v, state: feature.LifecycleSummary{Operation: id, Phase: "prepared", SourceID: v.target.SourceID, Location: v.location, Repository: v.expected}}, nil
}

func (a *App) catalogSourceTaskGuard(v *catalogSourceIntent, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	if a.catalogSourceValid(v) != nil || j != &a.catalog.job || generation != v.firstGeneration {
		return invalidLifecycleGuard()
	}
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: fmt.Sprintf("catalog-source:%s:%d", v.base.EntryID, v.before.Revision), Generation: generation}}}
}

func (a *App) applyCatalogSource(e *cmdexec.Execution) error {
	if e == nil || e.Kernel == nil || !e.Kernel.Running() || lifecycleOf(e) == nil || lifecycleOf(e).catalogSource == nil {
		return fmt.Errorf("缺少正式来源执行合同")
	}
	v := lifecycleOf(e).catalogSource
	if !catalogSourceCommand(v.id) || v.id != e.Result.CommandID || v.saved || e.Kernel.Binding != v.binding || v.binding == nil {
		return fmt.Errorf("来源执行合同不完整或已结算")
	}
	if err := a.catalogSourceValid(v); err != nil {
		return err
	}
	a.catalog.fromPanel = v.fromPanel
	e.Result.Data = v.result
	location, expected := v.location, v.expected
	a.runTask(e, a.commands.activeTask, &a.catalog.job, location, "catalog-source-validate", taskResources{executor: v.binding.Executor(), binding: v.binding, sourceID: v.target.SourceID}, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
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
		v.validatedIdentity, v.result.Validated = prepared.Repo.Identity(), true
		e.Result.Data = v.result
	}) {
		return cmdkernel.ErrClosed
	}
	next, ref, err := a.prepareObservedCatalogSource(v, prepared.Repo)
	if err != nil {
		return err
	}
	// Capture before constructing the durable scene, not after saving the
	// source choice. Every open owner is either reused/reloaded or retired.
	if !v.archived {
		for _, owner := range v.owners {
			if !a.allowCommentPublication(owner.owner, owner.owner.current()) {
				return fmt.Errorf("评论输入尚未交接，来源选择未保存")
			}
		}
	}
	p, err := a.prepareCatalogSourceInstallation(v, prepared, next, ref)
	if err != nil {
		return err
	}
	v.installation = p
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
	if err := a.publishCatalogSourceBinding(e, next, ref); err != nil {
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
		a.resume.persisted = true
		v.result.SnapshotSaved = true
		e.Result.Data = v.result
	}
	return a.installCatalogSource(e, p)
}

func (a *App) publishCatalogSourceBinding(e *cmdexec.Execution, next repocatalog.Catalog, ref repocatalog.Reference) error {
	if e == nil || lifecycleOf(e) == nil || lifecycleOf(e).catalogSource == nil || a.commands.activeTask == nil || a.commands.activeTask.Execution != e || a.commands.activeTask.Slot != &a.catalog.job {
		return fmt.Errorf("缺少来源验证任务合同")
	}
	v, task := lifecycleOf(e).catalogSource, a.commands.activeTask
	if err := a.catalogSourceValid(v); err != nil {
		return err
	}
	actual, _, source, err := next.Lookup(ref.SourceID)
	if err != nil || actual != ref || ref.EntryID != v.base.EntryID || !v.result.Validated || source.CanonicalIdentity != v.validatedIdentity || catalogSourceChoiceKey(next, ref) == "" {
		return fmt.Errorf("来源绑定缺少确切验证及选择合同")
	}
	g := a.catalogSourceTaskGuard(v, task.Slot, task.Generation)
	changed := cmdkernel.Key(v.before) != cmdkernel.Key(next)
	if changed {
		if err := v.store.Update(v.before.Revision, nil, func(c *repocatalog.Catalog) error { *c = next.Clone(); return nil }); err != nil {
			e.Fail("catalog_save_failed", err.Error())
			return err
		}
	}
	current := v.store.Snapshot()
	swap := func() cmdkernel.StateToken {
		v.target, v.saved, v.choiceKey = ref, true, catalogSourceChoiceKey(current, ref)
		v.result.SourceID, v.result.CatalogSaved = ref.SourceID, changed
		e.Result.Data = v.result
		a.syncCatalogNames()
		return a.uiStateToken()
	}
	if !changed {
		swap()
		return nil
	}
	b, z := catalogClosureTarget(v.before, v.base, v.id, "registered"), catalogClosureTarget(current, ref, v.id, "saved")
	return task.Kernel.Commit(g, []cmdkernel.Effect{{Kind: "catalog.source.bound", Before: b, After: z}}, swap)
}

func (a *App) prepareCatalogSourcePanel(v *catalogSourceIntent, p *catalogSourceInstallation) error {
	p.panelState = a.catalog.panel.State
	p.drafts = cloneCatalogDrafts(a.catalog.panel.Drafts)
	p.panelBefore = catalogPanelFact(p.panelState, p.drafts, a.catalog.panel.ProfileDrafts, a.catalog.panelEpoch)
	unchanged := a.catalogWritePanelKey(v.draftKey) == v.panelKey
	if unchanged && p.drafts[v.draftKey] == nil && (p.panelState.Selected == "" || p.panelState.Selected == v.draftKey || p.panelState.Selected == v.base.EntryID) {
		p.panelState.Selected = v.target.SourceID
	}
	if raw := p.drafts[v.draftKey]; v.ownsDraft && raw != nil && sameCatalogDraft(*raw, v.submitted) && unchanged {
		delete(p.drafts, v.draftKey)
		p.panelState.Selected = v.target.SourceID
		if v.target.SourceID != v.draftKey && p.drafts[v.target.SourceID] == nil {
			p.renames = []catalogInputRename{{"catalog/" + v.draftKey + "/", "catalog/" + v.target.SourceID + "/"}}
		}
	}
	p.panelAfter = catalogPanelFact(p.panelState, p.drafts, a.catalog.panel.ProfileDrafts, a.catalog.panelEpoch)
	if p.panelAfter.Key != p.panelBefore.Key {
		p.panelAfter.Session++
	}
	if p.target == nil {
		return nil
	}
	p.state.Panels.Catalog.State, p.state.Panels.Catalog.Drafts = p.panelState, p.drafts
	for _, rename := range p.renames {
		for key, position := range p.state.Inputs {
			if next := catalogstate.RemapInputKey(key, rename.from, rename.to); next != key {
				p.state.Inputs[next] = position
				delete(p.state.Inputs, key)
			}
		}
		p.state.Focus = catalogstate.RemapInputKey(p.state.Focus, rename.from, rename.to)
	}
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
	if task == nil || task.Execution != e || task.Slot != &a.catalog.job || p == nil {
		return fmt.Errorf("缺少来源快照安装任务合同")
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
		z.SourceID = v.target.SourceID
		z.References, z.Worktrees, z.Stashes = len(p.runtime.refs), len(p.runtime.worktrees), len(p.runtime.stashes)
		effects = append(effects, cmdkernel.Effect{Kind: kind, Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&b)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&z)}}})
		for _, old := range p.retired {
			before := a.lifecycleValue(old, old.current(), old.repo, "open")
			after := before
			after.Phase = "closed"
			effects = append(effects, cmdkernel.Effect{Kind: "repository.closed", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.LifecycleFact.Of(&after)}}})
		}
		if p.reused {
			for _, j := range []*cmdexec.Slot{&p.page.primaryJob, &p.page.detailJob, &p.page.fileJob, &p.page.treeJob, &p.page.searchReading.job} {
				j.Stop()
			}
		}
	}
	if p.panelBefore != p.panelAfter {
		effects = append(effects, cmdkernel.Effect{Kind: "catalog.panel.changed", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&p.panelBefore)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&p.panelAfter)}}})
	}
	swap := func() cmdkernel.StateToken {
		if p.target != nil {
			if p.reused {
				p.target.repo, p.target.refs, p.target.worktrees, p.target.stashes = p.runtime.repo, p.runtime.refs, p.runtime.worktrees, p.runtime.stashes
				p.target.installSourcePages(p.runtime.pages.Snapshot(), p.runtime.pages.Index(), p.runtime.workPages)
				p.target.updateWorktreeRepository(p.runtime.repo)
			}
			a.installRepositoryOrder(p.kept, p.kept[p.selected])
			a.catalog.readings = p.state.SourceReadings
			a.prefs.OpenSessions, a.prefs.ActiveRepo = p.state.Sessions, p.state.ActiveRepo
			if p.page.repo.Location() == p.runtime.repo.Location() {
				p.page.pageState = p.page.withRepo(p.runtime.repo)
			}
			p.page.awaitRestore(&p.reading)
			p.page.detail.next.selected = false
			v.owner, v.page, v.installed = p.target, p.page, true
			v.navigation = kind != "repository.reloaded"
			v.result.Installed, v.result.ReusedSession, v.result.Retired = true, p.reused, len(p.retired)
			reading := &catalogReloadTarget{owner: p.target, page: p.page, guard: a.historyOwnerGuard(p.target, p.page), prepared: true, emptySearch: p.page.kind == pagekind.Search && !restoreCodeSearch(p.reading)}
			lifecycleOf(e).catalogReload = &catalogReloadIntent{store: v.store, ref: v.target, sourceKey: catalogActivationSourceKey(v.store.Snapshot(), v.target), targets: []*catalogReloadTarget{reading}}
			a.fileCache.clear()
			a.navigator.dirty = true
		}
		if p.panelBefore != p.panelAfter {
			a.catalog.inputSession++
			a.catalog.panel.State, a.catalog.panel.Drafts, a.catalog.panelEpoch = p.panelState, p.drafts, p.panelAfter.Session
			a.installCatalogInputRenames(p.renames)
		}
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
