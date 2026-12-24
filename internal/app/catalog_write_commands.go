package app

import (
	"context"
	"fmt"
	"maps"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// Catalog writes own one durable candidate and any subsequent source reads.
// The plan never borrows a UI draft, and metadata-only writes need no executor.
type catalogWriteIntent struct {
	id                         string
	args                       cmdexec.Args
	store                      *repocatalog.Store
	before, next               repocatalog.Catalog
	ref                        repocatalog.Reference
	candidate, submitted       catalogDraft
	location, expectedIdentity string
	validatedIdentity          string
	draftKey, panelKey         string
	fromPanel, ownsDraft       bool
	verify, saved              bool
	firstGeneration            uint64
	executor                   gitread.Executor
	defaultExecutor            gitread.Executor
	validationBinding          *gitread.Binding
	foreground                 *session
	origin                     *page
	dismissKey                 string
	dismissEpoch               uint64
	focusCanceled              bool
	reloads                    []*catalogReloadTarget
	result                     catalogWriteResult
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
	return id == "catalog.add" || id == "catalog.edit"
}

func (a *App) catalogWritePanelKey(key string) string {
	d, exists := a.catalog.panel.Drafts[key]
	return cmdkernel.Key(struct {
		Open              bool
		Section, Selected string
		Exists            bool
		Draft             *catalogDraft
	}{a.catalog.panel.Open, a.catalog.panel.Section, a.catalog.panel.Selected, exists, d})
}

func (a *App) resolveCatalogWrite(id string, args cmdexec.Args) (*readLifecycleIntent, error) {
	if !catalogWriteCommand(id) {
		return nil, fmt.Errorf("未知目录保存命令")
	}
	if reason := a.catalogChangeDisabled(); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.catalogPanelToken() {
		return nil, fmt.Errorf("仓库管理状态已变化，请重新查询")
	}
	args.Present = maps.Clone(args.Present)
	if args.Favorite != nil {
		value := *args.Favorite
		args.Favorite = &value
	}
	if args.Open != nil {
		value := *args.Open
		args.Open = &value
	}
	v := &catalogWriteIntent{id: id, args: args, store: a.catalog.store, before: a.catalog.store.Snapshot(), draftKey: "new", firstGeneration: a.catalog.job.Seq + 1}
	v.next = v.before.Clone()
	v.foreground = a.current()
	if v.foreground != nil {
		v.origin = v.foreground.current()
	}
	if a.catalog.panel.Open {
		v.fromPanel = true
		v.dismissKey = catalogPanelFact(a.catalog.panel.State, a.catalog.panel.Drafts, a.catalog.panel.ProfileDrafts, a.catalog.panelEpoch).Key
		v.dismissEpoch = a.catalog.panelEpoch
	}
	v.verify = id == "catalog.add" || args.Present["git"] || args.Present["python"]
	if id == "catalog.edit" {
		ref, _, source, err := v.before.Lookup(args.Repository)
		if err != nil {
			return nil, err
		}
		v.ref, v.draftKey = ref, ref.SourceID
		if args.Present["target"] {
			if v.verify || args.Direction != "" {
				return nil, fmt.Errorf("请单独设置 CLI 别名")
			}
			if err := v.next.SetCLIAlias(ref.EntryID, args.Target); err != nil {
				return nil, err
			}
		}
		v.expectedIdentity = source.CanonicalIdentity
		v.location = catalogSourceLocation(v.before, source)
		v.candidate = a.initialCatalogDraft(ref.SourceID)
		for field, value := range map[string]*string{"name": &v.candidate.Name, "group": &v.candidate.Group, "git": &v.candidate.Git, "python": &v.candidate.Python} {
			if args.Present[field] {
				*value = catalogArgumentText(args, field)
			}
		}
		if args.Favorite != nil {
			v.candidate.Favorite = *args.Favorite
		}
		v.submitted = v.candidate
		if v.verify {
			// Editing a program chooses a new source-local execution, while
			// preserving every source target field and omitted metadata field.
			v.candidate.Execution = ""
			for _, s := range a.sessions.All() {
				if actual, ok := a.catalogRefForSession(s); ok && actual == ref && s.unavailable == nil {
					if s.undo.busy {
						return nil, fmt.Errorf("请等待撤销或重做结束，原页面已保留")
					}
					p := s.current()
					if p == nil {
						return nil, fmt.Errorf("仓库页面合同不完整")
					}
					v.reloads = append(v.reloads, &catalogReloadTarget{owner: s, page: p, guard: a.historyOwnerGuard(s, p), selection: p.selected.revision, queryKey: cmdkernel.Key(p.query)})
				}
			}
		}
		if args.Direction != "" {
			if v.verify || args.Present["name"] || args.Present["group"] || args.Favorite != nil {
				return nil, fmt.Errorf("排序与属性编辑请分开提交")
			}
			var visible []string
			for _, entry := range catalogEntriesFor(v.before, a.catalog.panel.Query, a.catalog.panel.Mode) {
				visible = append(visible, entry.ID)
			}
			var err error
			v.next, err = repocatalog.PlanVisibleMove(v.before, ref.SourceID, args.Direction, visible)
			if err != nil {
				return nil, err
			}
		} else if !v.verify {
			var name, group *string
			if args.Present["name"] {
				name = &v.candidate.Name
			}
			if args.Present["group"] {
				group = &v.candidate.Group
			}
			if _, err := v.next.Manage(ref.SourceID, name, group, args.Favorite, "", nil); err != nil {
				return nil, err
			}
		}
	} else {
		v.candidate = catalogDraft{Kind: args.Kind, Path: args.Path, Host: args.Host, User: args.User, Port: args.Port, Git: args.Git, Python: args.Python, Adapter: args.Adapter, Connection: args.Connection, Execution: args.Execution, Name: args.Name, Group: args.Group}
		if args.Favorite != nil {
			v.candidate.Favorite = *args.Favorite
		}
		v.submitted = v.candidate
	}
	if v.verify {
		if a.win == nil && a.uiPost == nil {
			return nil, fmt.Errorf("此命令需要应用窗口")
		}
		location, executor, err := a.catalogCandidate(v.candidate)
		if err != nil {
			return nil, err
		}
		if id == "catalog.add" {
			if ref, ok := v.before.Resolve(location); ok {
				entry := v.before.Entries[ref.EntryID]
				if entry.DefaultSourceID != ref.SourceID {
					return nil, fmt.Errorf("来源已登记，请在访问来源中切换")
				}
				source := entry.Sources[ref.SourceID]
				v.ref, v.expectedIdentity = ref, source.CanonicalIdentity
				// A locator re-registration without an execution choice must not
				// silently replace an already managed source's valid program.
				if !args.Present["execution"] && !args.Present["git"] && !args.Present["python"] && !args.Present["adapter"] {
					v.candidate.Execution = source.ExecutionID
					location, executor, err = a.catalogCandidate(v.candidate)
					if err != nil {
						return nil, err
					}
				}
			}
		}
		v.location, v.executor = location, executor
		v.defaultExecutor = a.gitExecutor()
		binding, err := a.bindingForTask(executor)
		if err != nil {
			return nil, err
		}
		v.validationBinding = binding
	}
	selected := a.catalog.panel.Selected
	if actual, ok := v.before.Resolve(selected); ok {
		selected = actual.SourceID
	}
	visible := a.catalog.panel.Open && (a.catalog.panel.Section == "" || a.catalog.panel.Section == "repositories") && selected == v.draftKey
	if draft := a.catalog.panel.Drafts[v.draftKey]; visible && draft != nil && args.Direction == "" && sameCatalogDraft(*draft, v.submitted) {
		v.ownsDraft = true
	}
	v.panelKey = a.catalogWritePanelKey(v.draftKey)
	v.result = catalogWriteResult{EntryID: v.ref.EntryID, SourceID: v.ref.SourceID, ReloadTotal: len(v.reloads)}
	// An application write may discover an existing managed choice through a
	// previously unknown alias. Validation and post-save reading each own their
	// frozen Binding; the root must not pretend they necessarily use one program.
	return &readLifecycleIntent{id: id, route: id, args: args, application: true, location: v.location, catalogWrite: v, state: feature.LifecycleSummary{Operation: id, Phase: "prepared", SourceID: v.ref.SourceID, Location: v.location, Repository: v.expectedIdentity}}, nil
}

func (a *App) catalogWriteValid(v *catalogWriteIntent) error {
	if v == nil || a.closing || v.store == nil || a.catalog.store != v.store {
		return fmt.Errorf("仓库目录或保存目标已变化")
	}
	if v.saved {
		return nil
	}
	if v.store.Snapshot().Revision != v.before.Revision {
		return fmt.Errorf("仓库目录已变化，请重新查询")
	}
	if v.fromPanel && a.catalogWritePanelKey(v.draftKey) != v.panelKey {
		return fmt.Errorf("原仓库草稿已变化，请重新提交")
	}
	for _, target := range v.reloads {
		if target.owner.undo.busy {
			return fmt.Errorf("请等待撤销或重做结束，原页面已保留")
		}
	}
	return nil
}

// Prepare one actually observed source, retaining unrelated entries/profiles
// and omitted metadata. Persistence and actual receipts belong to the owner.
func (a *App) prepareObservedCatalogWrite(v *catalogWriteIntent, r *gitread.Repo) (repocatalog.Catalog, repocatalog.Reference, error) {
	if v == nil || r == nil || !v.verify {
		return repocatalog.Catalog{}, repocatalog.Reference{}, fmt.Errorf("缺少仓库验证结果")
	}
	if v.expectedIdentity != "" && r.Identity() != v.expectedIdentity {
		return repocatalog.Catalog{}, repocatalog.Reference{}, errSourceChanged()
	}
	next := v.before.Clone()
	d := v.candidate
	existing, known := v.before.Resolve(r.Identity())
	if v.id == "catalog.add" && known && !v.args.Present["execution"] && !v.args.Present["git"] && !v.args.Present["python"] && !v.args.Present["adapter"] {
		d.Execution = v.before.Entries[existing.EntryID].Sources[existing.SourceID].ExecutionID
	}
	execution, connection, err := a.installCandidateProfiles(&next, d, v.executor)
	if err != nil {
		return repocatalog.Catalog{}, repocatalog.Reference{}, err
	}
	source := repocatalog.Source{Kind: repocatalog.Kind(d.Kind), ExecutionID: execution, CanonicalIdentity: r.Identity(), TargetObserved: true, WorktreeLocations: []string{v.location, r.Location()}}
	if source.Kind == repocatalog.LocalGit {
		source.Local = &repocatalog.LocalLocation{Path: r.Path}
	} else {
		source.SSH = &repocatalog.SSHLocation{ConnectionID: connection, Path: r.Path}
	}
	ref, err := next.RegisterObserved(source, []string{v.location, r.Location()})
	if err != nil {
		return repocatalog.Catalog{}, repocatalog.Reference{}, err
	}
	var name, group *string
	if v.args.Present["name"] || v.id == "catalog.add" && !known && v.ref.SourceID == "" {
		value := d.Name
		if v.id == "catalog.add" && value == "" {
			value = repoName(&session{repo: r})
		}
		name = &value
	}
	if v.args.Present["group"] {
		group = &d.Group
	}
	var archived *bool
	if v.id == "catalog.add" {
		value := false
		archived = &value
	}
	if _, err = next.Manage(ref.SourceID, name, group, v.args.Favorite, execution, archived); err != nil {
		return repocatalog.Catalog{}, repocatalog.Reference{}, err
	}
	return next, ref, nil
}

func catalogWriteTarget(c repocatalog.Catalog, ref repocatalog.Reference, v *catalogWriteIntent, phase string) cmdkernel.Target {
	if entry, ok := c.Entries[ref.EntryID]; ok {
		if _, ok := entry.Sources[ref.SourceID]; ok {
			return catalogClosureTarget(c, ref, v.id, phase)
		}
	}
	fact := feature.DescribeCatalog(c)
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.CatalogFact.Of(&fact), feature.LifecycleFact.Of(&feature.LifecycleSummary{Operation: v.id, Phase: phase, SourceID: ref.SourceID, Location: v.location, Repository: v.expectedIdentity})}}
}

// The storage CAS succeeds before the non-failing business swap. Only a draft
// this submission actually owns may be cleared; unrelated/hidden raw input stays.
func (a *App) publishCatalogWrite(e *cmdexec.Execution, next repocatalog.Catalog, ref repocatalog.Reference) error {
	if e == nil || lifecycleOf(e) == nil || lifecycleOf(e).catalogWrite == nil || e.Kernel == nil || !e.Kernel.Running() || e.Kernel.Applying {
		return fmt.Errorf("缺少正式目录保存合同")
	}
	v := lifecycleOf(e).catalogWrite
	if !catalogWriteCommand(v.id) || e.Result.CommandID != v.id || v.saved {
		return fmt.Errorf("目录保存合同已结算或不匹配")
	}
	if err := a.catalogWriteValid(v); err != nil {
		return err
	}
	g := lifecycleOf(e).guard
	task := a.commands.activeTask
	if task != nil && task.Execution == e {
		g = a.typedTaskGuard(e, task.Slot, task.Generation)
	}
	actual, _, source, err := next.Lookup(ref.SourceID)
	if err != nil || actual != ref {
		return fmt.Errorf("目录保存目标合同不完整")
	}
	if v.verify && (!v.result.Validated || v.validatedIdentity == "" || !source.TargetObserved || source.CanonicalIdentity != v.validatedIdentity) {
		return fmt.Errorf("缺少实际仓库验证事实")
	}
	if v.id == "catalog.edit" {
		if original, ok := next.Resolve(v.ref.SourceID); !ok || original != ref {
			return fmt.Errorf("目录保存目标已被替换")
		}
	}
	before := v.store.Snapshot()
	changed := cmdkernel.Key(before) != cmdkernel.Key(next)
	if changed {
		if err := v.store.Update(v.before.Revision, nil, func(c *repocatalog.Catalog) error { *c = next.Clone(); return nil }); err != nil {
			e.Fail("catalog_save_failed", err.Error())
			return err
		}
	}
	after := v.store.Snapshot()
	effects := []cmdkernel.Effect{}
	if changed {
		kind := "catalog.entry.configured"
		if v.id == "catalog.add" {
			kind = "catalog.entry.registered"
		}
		if v.args.Direction != "" {
			kind = "catalog.order.applied"
		}
		effects = append(effects, cmdkernel.Effect{Kind: kind, Before: catalogWriteTarget(before, v.ref, v, "registered"), After: catalogWriteTarget(after, ref, v, "saved")})
	}
	state := a.catalog.panel.State
	drafts := cloneCatalogDrafts(a.catalog.panel.Drafts)
	beforePanel := catalogPanelFact(state, a.catalog.panel.Drafts, a.catalog.panel.ProfileDrafts, a.catalog.panelEpoch)
	clearDraft := false
	if current := drafts[v.draftKey]; v.ownsDraft && current != nil && a.catalogWritePanelKey(v.draftKey) == v.panelKey && sameCatalogDraft(*current, v.submitted) {
		delete(drafts, v.draftKey)
		if v.id == "catalog.add" {
			state.Selected = ref.SourceID
		}
		clearDraft = true
	}
	afterPanel := catalogPanelFact(state, drafts, a.catalog.panel.ProfileDrafts, a.catalog.panelEpoch)
	if beforePanel.Key != afterPanel.Key {
		afterPanel.Session++
		effects = append(effects, cmdkernel.Effect{Kind: "catalog.panel.changed", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&beforePanel)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&afterPanel)}}})
	}
	swap := func() cmdkernel.StateToken {
		v.saved, v.ref = true, ref
		v.result.EntryID, v.result.SourceID, v.result.CatalogChanged = ref.EntryID, ref.SourceID, changed
		e.Result.Data = v.result
		if clearDraft {
			a.catalog.inputSession++
			a.catalog.panel.State, a.catalog.panel.Drafts = state, drafts
			a.catalog.panelEpoch = afterPanel.Session
			if v.id == "catalog.add" {
				a.installCatalogInputRenames([]catalogInputRename{{"catalog/new/", "catalog/" + ref.SourceID + "/"}})
			}
		}
		if v.dismissKey == beforePanel.Key && v.dismissEpoch == beforePanel.Session {
			v.dismissKey, v.dismissEpoch = afterPanel.Key, afterPanel.Session
		}
		a.syncCatalogNames()
		return a.uiStateToken()
	}
	if len(effects) == 0 {
		swap()
		return nil
	}
	if task != nil && task.Execution == e {
		return task.Kernel.Commit(g, effects, swap)
	}
	return e.Kernel.Commit(g, effects, swap)
}

func (a *App) catalogWriteTaskGuard(v *catalogWriteIntent, j *cmdexec.Slot, generation uint64) cmdkernel.Guard {
	if a.catalogWriteValid(v) != nil {
		return invalidLifecycleGuard()
	}
	if !v.saved {
		if j != &a.catalog.job || generation != v.firstGeneration {
			return invalidLifecycleGuard()
		}
		return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "catalog-write:" + cmdkernel.Key(v.before) + ":" + v.panelKey, Generation: generation}}}
	}
	return cmdkernel.Guard{}
}

func (a *App) applyCatalogWrite(e *cmdexec.Execution) error {
	v := lifecycleOf(e).catalogWrite
	if err := a.catalogWriteValid(v); err != nil {
		return err
	}
	e.Result.Data = v.result
	if !v.verify {
		return a.publishCatalogWrite(e, v.next, v.ref)
	}
	a.catalog.fromPanel = v.fromPanel
	a.runTask(e, a.commands.activeTask, &a.catalog.job, v.location, "catalog-validate", taskResources{executor: v.executor, binding: v.validationBinding, sourceID: v.ref.SourceID}, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		r, err := gitread.Open(ctx, v.location)
		if err != nil {
			return nil, err
		}
		if v.expectedIdentity != "" && r.Identity() != v.expectedIdentity {
			return nil, errSourceChanged()
		}
		return func() {
			before, after := lifecycleOf(e).state, a.lifecycleValue(nil, nil, r, "validated")
			if !a.publishReadLifecycle(e, "repository.validated", before, after, func() {
				v.validatedIdentity, v.result.Validated = r.Identity(), true
				e.Result.Data = v.result
			}) {
				return
			}
			next, ref, err := a.prepareObservedCatalogWrite(v, r)
			if err == nil {
				err = a.publishCatalogWrite(e, next, ref)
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

// Each read phase captures the persisted source choice. A late validation may
// discover an alias, but it cannot redirect the validation task already run.
func (a *App) continueCatalogWrite(e *cmdexec.Execution) error {
	v := lifecycleOf(e).catalogWrite
	if !v.saved {
		return fmt.Errorf("缺少已保存目录事实")
	}
	if v.id == "catalog.add" && v.args.Open != nil && *v.args.Open {
		activation, binding, err := a.prepareCatalogActivation(cmdexec.Args{Repository: v.ref.SourceID}, &v.defaultExecutor)
		if err != nil {
			return err
		}
		activation.foreground, activation.origin = v.foreground, v.origin
		activation.panelKey, activation.panelEpoch = v.dismissKey, v.dismissEpoch
		activation.focusCanceled = v.focusCanceled
		lifecycleOf(e).catalogActivation, lifecycleOf(e).binding = activation, binding
		return a.applyCatalogActivation(e)
	}
	if len(v.reloads) == 0 {
		return nil
	}
	c := v.store.Snapshot()
	sourceKey := catalogActivationSourceKey(c, v.ref)
	if sourceKey == "" {
		return fmt.Errorf("目录已保存，来源读取合同不完整")
	}
	executor, err := catalogSourceExecutor(c, v.ref, v.defaultExecutor)
	if err != nil {
		return err
	}
	binding := v.validationBinding
	// Bound SSH transport handles are private runtime fields. Compare the
	// explicit configuration value, then retain the already frozen handle when
	// the persisted choice is the same; transport pointers cannot cause a rebind.
	if binding == nil || cmdkernel.Key(binding.Executor()) != cmdkernel.Key(executor) {
		binding, err = a.bindingForTask(executor)
		if err != nil {
			return err
		}
	}
	return a.startCatalogReload(e, &catalogReloadIntent{store: v.store, ref: v.ref, sourceKey: sourceKey, targets: v.reloads}, binding)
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
