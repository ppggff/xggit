package app

// Cross-feature coordination. Bind a catalog reload to the original sources, reading targets
// and task generations.

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/workspace"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// A catalog change's required reading owns exact targets and actual task
// leases. Both writers and source transitions compose this concrete lifecycle;
// no old dispatcher, mutable UI draft, or callback is accepted here.
type catalogReloadIntent struct {
	route     catalog.Route
	targets   []*catalogReloadTarget
	completed int
}

type catalogReloadTarget struct {
	owner     *session
	page      *page
	guard     cmdkernel.Guard
	selection uint64
	queryKey  string
	progress  catalog.ReloadProgress
}

func (a *App) startCatalogReload(e *cmdexec.Execution, v *catalogReloadIntent, binding *gitread.Binding) error {
	if e == nil || e.Kernel == nil || !e.Kernel.Running() || e.Kernel.Applying || lifecycleOf(e) == nil || lifecycleOf(e).catalogReload != nil || v == nil || len(v.targets) == 0 || binding == nil {
		return fmt.Errorf("缺少正式目录重载合同")
	}
	lifecycleOf(e).catalogReload, lifecycleOf(e).binding = v, binding
	for _, target := range v.targets {
		if !a.catalogReloadTargetValid(v, target) {
			e.Fail("catalog_reload_target_changed", "目录已保存，原页面已变化，未重载该页面")
			continue
		}
		target.progress.Expect(target.owner.workJob.Seq)
		location, identity := target.owner.repo.Location(), target.owner.repo.Identity()
		a.runTask(e, a.commands.activeTask, target.owner.worktreeReadSlot(), location, "catalog-reload", taskResources{executor: binding.Executor(), binding: binding, sourceID: v.route.Reference().SourceID}, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
			prepared, err := historyread.Discover(ctx, location, identity)
			if err != nil {
				return nil, err
			}
			return func() {
				if err := a.installCatalogReload(e, target, prepared); err != nil {
					a.commandContentFailure(err)
				}
			}, nil
		})
	}
	return nil
}

func (a *App) beginCatalogReloadReading(e *cmdexec.Execution, v *catalogReloadIntent, target *catalogReloadTarget) error {
	if e == nil || e.Kernel == nil || !e.Kernel.Running() || e.Kernel.Applying || lifecycleOf(e) == nil || lifecycleOf(e).catalogReload != v || !a.catalogReloadTargetValid(v, target) || !target.progress.Prepared() || !target.page.restoreParked() {
		return fmt.Errorf("缺少已安装的目录阅读快照")
	}
	a.loadModules(target.owner)
	a.restoreCommandPage(e, a.commands.activeTask, target.owner, target.page)
	return nil
}

func (a *App) catalogReloadTargetValid(v *catalogReloadIntent, target *catalogReloadTarget) bool {
	if v == nil || target == nil || target.owner == nil || target.page == nil || !v.route.Holds(a.catalogHost()) {
		return false
	}
	s, p := target.owner, target.page
	check := catalog.ReloadCheck{
		Prepared: target.progress.Prepared(), Busy: s.undoRun.progress.Busy(),
		Available: a.sessions.Contains(s) && s.pages.Contains(p) && s.current() == p && !s.unavailable.Present(),
		Guard:     target.guard, Selection: target.selection, Query: target.queryKey,
	}
	return check.Valid(func() cmdkernel.Guard { return a.liveOpenPageGuard(s, p) }, func() uint64 { return p.timeline.Selected().Revision() }, func() gitread.Query { return p.timeline.Query() })
}

func catalogReloadTaskTarget(v *catalogReloadIntent, j *cmdexec.Slot) *catalogReloadTarget {
	if v == nil {
		return nil
	}
	for _, target := range v.targets {
		p, s := target.page, target.owner
		if s != nil && p != nil && (j == s.worktreeReadSlot() || j == s.moduleReadSlot() || j == p.primaryReadSlot() || j == p.detailReadSlot() || j == p.fileReadSlot() || j == p.treeReadSlot() || j == p.searchReadSlot()) {
			return target
		}
	}
	return nil
}

func (a *App) trackCatalogReloadTask(e *cmdexec.Execution, j *cmdexec.Slot) {
	if lifecycleOf(e) == nil || lifecycleOf(e).catalogReload == nil {
		return
	}
	if target := catalogReloadTaskTarget(lifecycleOf(e).catalogReload, j); target != nil {
		target.progress.Track(j)
	}
}

// Reload metadata and the active reading in place. Undo payloads, all page
// identities, unrelated pages and raw draft input remain owned by the session.
func (a *App) installCatalogReload(e *cmdexec.Execution, target *catalogReloadTarget, prepared historyread.Repository) error {
	v := lifecycleOf(e).catalogReload
	if !a.catalogReloadTargetValid(v, target) || target.progress.Prepared() || prepared.Repo == nil || prepared.Repo.Identity() != target.owner.repo.Identity() {
		return fmt.Errorf("目录已保存，原页面重载目标已变化")
	}
	s, p := target.owner, target.page
	if !a.allowCommentPublication(s, p) {
		e.Fail("input_blocked", "目录配置已保存；评论输入尚未交接，原页面保持，请处理输入后刷新页面")
		return fmt.Errorf("目录已保存，页面重载被评论输入阻止")
	}
	saved, err := cloneCatalogPageReading(pageSnapshot(p))
	if err != nil {
		return err
	}
	for _, j := range []*cmdexec.Slot{p.primaryReadSlot(), p.detailReadSlot(), p.fileReadSlot(), p.treeReadSlot(), p.searchReadSlot()} {
		j.Stop()
	}
	before, after := a.lifecycleValue(s, p, p.repo, "reading"), a.lifecycleValue(s, p, prepared.Repo, "reloaded")
	after.References, after.Worktrees, after.Stashes = len(prepared.Refs), len(prepared.Worktrees), len(prepared.Stashes)
	if !a.publishReadLifecycle(e, "repository.reloaded", before, after, func() {
		s.updateWorktreeRepository(prepared.Repo)
		s.installReferences(prepared)
		p.awaitRestore(&saved)
		target.progress.Install(saved.savedSearch.EmptyOnRestore(p.Kind(), saved.Inputs != nil))
	}) {
		return cmdkernel.ErrClosed
	}
	return a.beginCatalogReloadReading(e, v, target)
}

func cloneCatalogPageReading(reading savedPage) (savedPage, error) {
	return workspace.CopyValue(reading)
}

func (a *App) coordinateCatalogReload(e *cmdexec.Execution) {
	if lifecycleOf(e) == nil || lifecycleOf(e).catalogReload == nil {
		return
	}
	v := lifecycleOf(e).catalogReload
	for _, target := range v.targets {
		if target.progress.Watching() && a.catalogReloadTargetValid(v, target) {
			target.progress.Observe(target.page.ID(), target.page.Kind(), e.Kernel.Result.Receipts)
		}
	}
}

// Run after a task's callback has registered all required children. A primary
// publication can start its selected file/context read after commit observers;
// that intermediate moment is not a completed target reload.
func (a *App) settleCatalogReloads(e *cmdexec.Execution) {
	a.coordinateCatalogReload(e)
	if lifecycleOf(e) == nil || lifecycleOf(e).catalogReload == nil {
		return
	}
	v := lifecycleOf(e).catalogReload
	for _, target := range v.targets {
		if !target.progress.WaitingForTasks() || !a.catalogReloadTargetValid(v, target) || !panelNavigationReady(target.page) {
			continue
		}
		if target.progress.Settle(a.commands.activeTask) {
			v.completed++
		}
	}
	a.coordinateCatalogWrite(e)
	a.coordinateCatalogSource(e)
}
