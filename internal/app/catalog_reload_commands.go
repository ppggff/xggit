package app

import (
	"context"
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
)

// A catalog change's required reading owns exact targets and actual task
// leases. Both writers and source transitions compose this concrete lifecycle;
// no old dispatcher, mutable UI draft, or callback is accepted here.
type catalogReloadIntent struct {
	store     *repocatalog.Store
	ref       repocatalog.Reference
	sourceKey string
	targets   []*catalogReloadTarget
	completed int
}

type catalogReloadTarget struct {
	owner           *session
	page            *page
	guard           cmdkernel.Guard
	selection       uint64
	queryKey        string
	generation      uint64
	prepared, ready bool
	completed       bool
	emptySearch     bool
	tasks           map[*cmdexec.Slot]*cmdexec.Task
}

func (a *App) startCatalogReload(e *cmdexec.Execution, v *catalogReloadIntent, binding *gitread.Binding) error {
	if e == nil || e.Kernel == nil || !e.Kernel.Running() || e.Kernel.Applying || lifecycleOf(e) == nil || lifecycleOf(e).catalogReload != nil || v == nil || v.store == nil || v.sourceKey == "" || len(v.targets) == 0 || binding == nil {
		return fmt.Errorf("缺少正式目录重载合同")
	}
	lifecycleOf(e).catalogReload, lifecycleOf(e).binding = v, binding
	for _, target := range v.targets {
		if !a.catalogReloadTargetValid(v, target) {
			e.Fail("catalog_reload_target_changed", "目录已保存，原页面已变化，未重载该页面")
			continue
		}
		target.generation = target.owner.workJob.Seq + 1
		location, identity := target.owner.repo.Location(), target.owner.repo.Identity()
		a.runTask(e, a.commands.activeTask, &target.owner.workJob, location, "catalog-reload", taskResources{executor: binding.Executor(), binding: binding, sourceID: v.ref.SourceID}, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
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
	if e == nil || e.Kernel == nil || !e.Kernel.Running() || e.Kernel.Applying || lifecycleOf(e) == nil || lifecycleOf(e).catalogReload != v || !a.catalogReloadTargetValid(v, target) || !target.prepared || !target.page.restoreParked() {
		return fmt.Errorf("缺少已安装的目录阅读快照")
	}
	a.loadModules(target.owner)
	a.restoreCommandPage(e, a.commands.activeTask, target.owner, target.page)
	return nil
}

func (a *App) catalogReloadTargetValid(v *catalogReloadIntent, target *catalogReloadTarget) bool {
	if v == nil || target == nil || target.owner == nil || target.page == nil || a.closing || v.store == nil || a.catalog.store != v.store || v.sourceKey == "" || catalogActivationSourceKey(v.store.Snapshot(), v.ref) != v.sourceKey {
		return false
	}
	s, p := target.owner, target.page
	if !a.sessions.Contains(s) || !s.pages.Contains(p) || s.current() != p || s.unavailable != nil || s.undo.busy {
		return false
	}
	if !target.prepared {
		return target.guard.Matches(a.liveOpenPageGuard(s, p)) && target.selection == p.selected.revision && target.queryKey == cmdkernel.Key(p.query)
	}
	return true
}

func catalogReloadTaskTarget(v *catalogReloadIntent, j *cmdexec.Slot) *catalogReloadTarget {
	if v == nil {
		return nil
	}
	for _, target := range v.targets {
		p, s := target.page, target.owner
		if s != nil && p != nil && (j == &s.workJob || j == &s.moduleJob || j == &p.primaryJob || j == &p.detailJob || j == &p.fileJob || j == &p.treeJob || j == &p.searchReading.job) {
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
		if target.tasks == nil {
			target.tasks = map[*cmdexec.Slot]*cmdexec.Task{}
		}
		target.tasks[j] = j.Command
	}
}

// Reload metadata and the active reading in place. Undo payloads, all page
// identities, unrelated pages and raw draft input remain owned by the session.
func (a *App) installCatalogReload(e *cmdexec.Execution, target *catalogReloadTarget, prepared historyread.Repository) error {
	v := lifecycleOf(e).catalogReload
	if !a.catalogReloadTargetValid(v, target) || target.prepared || prepared.Repo == nil || prepared.Repo.Identity() != target.owner.repo.Identity() {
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
	for _, j := range []*cmdexec.Slot{&p.primaryJob, &p.detailJob, &p.fileJob, &p.treeJob, &p.searchReading.job} {
		j.Stop()
	}
	before, after := a.lifecycleValue(s, p, p.repo, "reading"), a.lifecycleValue(s, p, prepared.Repo, "reloaded")
	after.References, after.Worktrees, after.Stashes = len(prepared.Refs), len(prepared.Worktrees), len(prepared.Stashes)
	if !a.publishReadLifecycle(e, "repository.reloaded", before, after, func() {
		s.updateWorktreeRepository(prepared.Repo)
		s.refs, s.worktrees, s.stashes = prepared.Refs, prepared.Worktrees, prepared.Stashes
		p.awaitRestore(&saved)
		target.prepared = true
		target.emptySearch = p.kind == pagekind.Search && !restoreCodeSearch(saved)
	}) {
		return cmdkernel.ErrClosed
	}
	return a.beginCatalogReloadReading(e, v, target)
}

func cloneCatalogPageReading(reading savedPage) (savedPage, error) {
	// Reuse the detached snapshot codec; no live map/slice/editor is lent to
	// the reload, and no pending Undo transaction is serialized away.
	value, err := cloneCatalogReading(savedSession{Pages: []savedPage{reading}})
	if err != nil {
		return savedPage{}, err
	}
	return value.Pages[0], nil
}

func (a *App) coordinateCatalogReload(e *cmdexec.Execution) {
	if lifecycleOf(e) == nil || lifecycleOf(e).catalogReload == nil {
		return
	}
	v := lifecycleOf(e).catalogReload
	for _, target := range v.targets {
		if !target.prepared || target.completed || !a.catalogReloadTargetValid(v, target) {
			continue
		}
		for _, receipt := range e.Kernel.Result.Receipts {
			for _, effect := range receipt.Effects {
				if feature.LifecycleFact.In(effect.After) != nil && feature.LifecycleFact.In(effect.After).PageID == target.page.id && (bodyFact.In(effect.After) != nil && bodyFact.In(effect.After).Status == "ready" || effect.Kind == "page.restored" && (target.emptySearch || target.page.kind == pagekind.Todo)) {
					target.ready = true
				}
			}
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
		if target.completed || !target.ready || !a.catalogReloadTargetValid(v, target) || !panelNavigationReady(target.page) {
			continue
		}
		finished := len(target.tasks) > 0
		for j, task := range target.tasks {
			// A slot's previous failure/busy state is not this execution's
			// fact. Inspect only the task and generation actually admitted by
			// this reload, including the current fully-applied callback.
			if task == nil || j.Seq != task.Generation || j.Busy || !j.Completed || j.Err != "" || task.Override != "" && task.Override != "ok" {
				finished = false
				break
			}
			if task.Done && task.Kernel.State.Status != "ok" || !task.Done && task != a.commands.activeTask {
				finished = false
				break
			}
		}
		if finished {
			target.completed = true
			v.completed++
		}
	}
	a.coordinateCatalogWrite(e)
	a.coordinateCatalogSource(e)
}
