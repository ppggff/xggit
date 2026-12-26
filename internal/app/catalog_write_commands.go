package app

import (
	"context"
	"errors"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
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

type catalogWriteResult struct {
	EntryID        string `json:"entryId"`
	SourceID       string `json:"sourceId"`
	Validated      bool   `json:"validated"`
	CatalogChanged bool   `json:"catalogChanged"`
	ReloadTotal    int    `json:"reloadTotal"`
	Reloaded       int    `json:"reloaded"`
	Opened         bool   `json:"opened"`
	ReadingReady   bool   `json:"readingReady"`
	Activated      bool   `json:"activated"`
}

func catalogWriteCommand(id string) bool {
	return id == catalog.AddCommand || id == catalog.EditCommand
}

func (a *App) resolveCatalogWrite(id string, args cmdexec.Args) (*readLifecycleIntent, error) {
	h, v := a.catalogHost(), &catalogWriteIntent{firstGeneration: a.catalog.Slot().Seq + 1, foreground: a.current(), window: a.catalog.Showing()}
	if v.foreground != nil {
		v.origin = v.foreground.current()
	}
	var err error
	switch id {
	case catalog.AddCommand:
		v.opens = args.Open != nil && *args.Open
		v.saving, err = catalog.PrepareAdding(h, catalogFields(args), args.ProjectionToken)
	case catalog.EditCommand:
		change := catalog.Properties{Repository: args.Repository, Fields: catalogFields(args), Direction: args.Direction, Token: args.ProjectionToken}
		if args.Present["target"] {
			change.Alias = &args.Target
		}
		v.saving, err = catalog.PrepareProperties(h, change)
	default:
		err = fmt.Errorf("未知目录保存命令")
	}
	if err != nil {
		return nil, err
	}
	if v.saving.Verifies() {
		if v.reloads, err = a.catalogReloads(v.saving.Reference()); err != nil {
			return nil, err
		}
		if a.win == nil && a.uiPost == nil {
			return nil, fmt.Errorf("此命令需要应用窗口")
		}
		v.defaultExecutor = a.gitExecutor()
		if err := v.saving.Reach(v.defaultExecutor); err != nil {
			return nil, err
		}
		if v.validationBinding, err = a.bindingForTask(v.saving.Executor()); err != nil {
			return nil, err
		}
	}
	ref := v.saving.Reference()
	v.result = catalogWriteResult{EntryID: ref.EntryID, SourceID: ref.SourceID, ReloadTotal: len(v.reloads)}
	// Verifying the repository and reading its pages may run different programs,
	// so the command itself names none.
	return &readLifecycleIntent{id: id, route: id, args: args, application: true, location: v.saving.Location(), catalogWrite: v, state: feature.LifecycleSummary{Operation: id, Phase: "prepared", SourceID: ref.SourceID, Location: v.saving.Location(), Repository: v.saving.Expected()}}, nil
}

// catalogFields are the fields of a source that the arguments name.
func catalogFields(args cmdexec.Args) catalog.Fields {
	named := func(name string, value string) *string {
		if !args.Present[name] {
			return nil
		}
		return &value
	}
	f := catalog.Fields{Kind: named("kind", args.Kind), Path: named("path", args.Path), Host: named("host", args.Host), User: named("user", args.User), Port: named("port", args.Port),
		Name: named("name", args.Name), Group: named("group", args.Group), Git: named("git", args.Git), Python: named("python", args.Python),
		Connection: named("connection", args.Connection), Execution: named("execution", args.Execution), Adapter: named("adapter", args.Adapter)}
	if args.Favorite != nil {
		value := *args.Favorite
		f.Favorite = &value
	}
	return f
}

// catalogReloads are the open pages that show a source.
func (a *App) catalogReloads(ref repocatalog.Reference) ([]*catalogReloadTarget, error) {
	var out []*catalogReloadTarget
	for _, s := range a.sessions.All() {
		if actual, ok := a.catalogRefForSession(s); !ok || actual != ref || s.unavailable.Present() {
			continue
		}
		if s.undoRun.busy {
			return nil, fmt.Errorf("请等待撤销或重做结束，原页面已保留")
		}
		p := s.current()
		if p == nil {
			return nil, fmt.Errorf("仓库页面合同不完整")
		}
		out = append(out, &catalogReloadTarget{owner: s, page: p, guard: a.historyOwnerGuard(s, p), selection: p.timeline.Selected().Revision(), queryKey: cmdkernel.Key(p.timeline.Query())})
	}
	return out, nil
}

func (a *App) catalogWriteValid(v *catalogWriteIntent) error {
	if err := v.saving.Valid(a.catalogHost()); err != nil || v.saving.Saved() {
		return err
	}
	for _, target := range v.reloads {
		if target.owner.undoRun.busy {
			return fmt.Errorf("请等待撤销或重做结束，原页面已保留")
		}
	}
	return nil
}

// catalogFound is what reading a repository tells the catalog about it.
func catalogFound(r *gitread.Repo) catalog.Found {
	return catalog.Found{Identity: r.Identity(), Path: r.Path, Location: r.Location(), Name: repoName(&session{repo: r})}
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
		return invalidLifecycleGuard()
	}
	if v.saving.Saved() {
		return cmdkernel.Guard{}
	}
	if j != a.catalog.Slot() || generation != v.firstGeneration {
		return invalidLifecycleGuard()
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
			err := saving.Observed(catalogFound(r))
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
	ref := v.saving.Reference()
	if v.opens {
		activation, binding, err := a.prepareCatalogActivation(cmdexec.Args{Repository: ref.SourceID}, &v.defaultExecutor)
		if err != nil {
			return err
		}
		activation.foreground, activation.origin = v.foreground, v.origin
		activation.window = v.window
		activation.focusCanceled = v.focusCanceled
		lifecycleOf(e).catalogActivation, lifecycleOf(e).binding = activation, binding
		return a.applyCatalogActivation(e)
	}
	if len(v.reloads) == 0 {
		return nil
	}
	route, err := a.catalog.RouteTo(ref)
	if err != nil {
		return fmt.Errorf("目录已保存，来源读取合同不完整")
	}
	executor, err := sourceaccess.Executor(a.catalog.Snapshot(), ref, v.defaultExecutor)
	if err != nil {
		return err
	}
	binding := v.validationBinding
	// A bound transport holds private handles, so only the configuration tells
	// whether the saved source is reached the same way.
	if binding == nil || cmdkernel.Key(binding.Executor()) != cmdkernel.Key(executor) {
		binding, err = a.bindingForTask(executor)
		if err != nil {
			return err
		}
	}
	return a.startCatalogReload(e, &catalogReloadIntent{route: route, targets: v.reloads}, binding)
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
		v.result.Opened, v.result.ReadingReady = activation.installed, activation.ready
		for _, receipt := range e.Kernel.Result.Receipts {
			for _, effect := range receipt.Effects {
				if effect.Kind == "repository.activated" {
					v.result.Activated = true
				}
			}
		}
	}
	e.Result.Data = v.result
}
