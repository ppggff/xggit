package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/repocatalog"
	"xggit/internal/workspacenav"
)

type catalogActivationIntent struct {
	store                      *repocatalog.Store
	ref                        repocatalog.Reference
	sourceKey                  string
	location, expectedIdentity string
	focus                      navigationFocus
	foreground, owner          *session
	placeholder                *session
	placeholderSnapshot        *savedSession
	origin, page               *page
	saved                      *savedSession
	panelKey                   string
	panelEpoch                 uint64
	installed, ready, settled  bool
	emptySearch, focusCanceled bool
	replacedForeground         bool
}

// Only for the in-memory JSON round trip below. Keep one normally
// encoded copy of repeated traversal tips; its decoded strings retain
// JSON's UTF-8 semantics. Never send this shortened value to storage.
func catalogCloneTrail(t savedTrail) (savedTrail, []int) {
	var tipOrigins []int // one-based visit containing the encoded IDs
	var previous map[string]int
	original := t.Visits
	for i := range original {
		p := &original[i]
		ids := p.Query.Tips
		// A pending or failed request may have a different traversal.
		// In that case encode the entire visit exactly as before.
		if len(ids) < largeVisitTips || p.PageID == "" ||
			p.RequestedQuery != nil && !slices.Equal(p.RequestedQuery.Query.Tips, ids) {
			continue
		}
		j, known := previous[p.PageID]
		if !known || original[j].Path != p.Path || !slices.Equal(original[j].Query.Tips, ids) {
			if previous == nil {
				previous = make(map[string]int)
			}
			j = i
			previous[p.PageID] = i
			if p.RequestedQuery == nil {
				continue
			}
		}
		if tipOrigins == nil {
			tipOrigins = make([]int, len(original))
			t.Visits = slices.Clone(original)
		}
		tipOrigins[i] = j + 1
		if j != i {
			t.Visits[i].Query.Tips = nil
		}
		if p.RequestedQuery != nil {
			request := *p.RequestedQuery
			request.Query.Tips = nil
			t.Visits[i].RequestedQuery = &request
		}
	}
	return t, tipOrigins
}

func cloneCatalogReading(reading savedSession) (savedSession, error) {
	var tipOrigins []int
	reading.Trail, tipOrigins = catalogCloneTrail(reading.Trail)
	raw, err := json.Marshal(reading)
	if err != nil {
		return savedSession{}, err
	}
	var out savedSession
	if err := json.Unmarshal(raw, &out); err != nil {
		return savedSession{}, err
	}
	// Restore only from the newly owned data, never from the input.
	for i, slot := range tipOrigins {
		if slot == 0 {
			continue
		}
		p := &out.Trail.Visits[i]
		p.Query.Tips = out.Trail.Visits[slot-1].Query.Tips
		if p.RequestedQuery != nil {
			p.RequestedQuery.Query.Tips = p.Query.Tips
		}
	}
	out.Trail.shareDecodedTips()
	return out, nil
}

// A source's execution and identity are relevant to an admitted read. Names,
// ordering, LastOpened and unrelated profile edits cannot redirect that read.
func catalogActivationSourceKey(c repocatalog.Catalog, ref repocatalog.Reference) string {
	entry, ok := c.Entries[ref.EntryID]
	if !ok || entry.Archived {
		return ""
	}
	source, ok := entry.Sources[ref.SourceID]
	if !ok {
		return ""
	}
	execution, ok := c.Executions[source.ExecutionID]
	if !ok {
		return ""
	}
	var connection repocatalog.ConnectionProfile
	if source.SSH != nil {
		connection, ok = c.Connections[source.SSH.ConnectionID]
		if !ok {
			return ""
		}
	}
	return cmdkernel.Key(struct {
		Source     repocatalog.Source
		Execution  repocatalog.ExecutionProfile
		Connection repocatalog.ConnectionProfile
		Default    string
	}{source, execution, connection, entry.DefaultSourceID})
}

func (a *App) prepareCatalogActivation(args cmdexec.Args, admittedDefault *gitread.Executor) (*catalogActivationIntent, *gitread.Binding, error) {
	if reason := a.catalogChangeDisabled(); reason != "" {
		return nil, nil, fmt.Errorf("%s", reason)
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.catalogPanelToken() {
		return nil, nil, fmt.Errorf("仓库管理状态已变化，请重新查询")
	}
	c := a.catalog.store.Snapshot()
	ref, entry, source, err := c.Lookup(args.Repository)
	if err != nil {
		return nil, nil, err
	}
	if entry.Archived {
		return nil, nil, fmt.Errorf("请先恢复已归档条目")
	}
	v := &catalogActivationIntent{store: a.catalog.store, ref: ref, sourceKey: catalogActivationSourceKey(c, ref), expectedIdentity: source.CanonicalIdentity, location: catalogSourceLocation(c, source), foreground: a.current(), focus: a.navigationFocus()}
	if v.sourceKey == "" {
		return nil, nil, fmt.Errorf("仓库来源合同不完整")
	}
	if v.foreground != nil {
		v.origin = v.foreground.current()
	}
	if a.catalog.panel.Open {
		v.panelKey = catalogPanelFact(a.catalog.panel.State, a.catalog.panel.Drafts, a.catalog.panel.ProfileDrafts, a.catalog.panelEpoch).Key
		v.panelEpoch = a.catalog.panelEpoch
	}
	for _, s := range a.sessions.All() {
		if current, ok := a.catalogRefForSession(s); ok && current == ref {
			if s.unavailable == nil {
				v.owner, v.page = s, s.current()
				v.ready = panelNavigationReady(v.page)
				v.emptySearch = v.page.kind == pagekind.Search && !restoreCodeSearch(pageSnapshot(v.page))
			} else {
				v.placeholder, v.placeholderSnapshot = s, s.unavailable
				saved, err := cloneCatalogReading(*s.unavailable)
				if err != nil {
					return nil, nil, err
				}
				v.saved, v.location = &saved, saved.Path
			}
			break
		}
	}
	if v.owner == nil && v.saved == nil {
		if reading, ok := a.catalogReading(ref); ok {
			saved, err := cloneCatalogReading(reading)
			if err != nil {
				return nil, nil, err
			}
			v.saved, v.location = &saved, saved.Path
		}
	}
	if !v.ready && a.win == nil && a.uiPost == nil {
		return nil, nil, fmt.Errorf("此命令需要应用窗口")
	}
	var binding *gitread.Binding
	if !v.ready {
		executor, ok := a.catalogExecutor(catalogSourceLocation(c, source))
		if admittedDefault != nil {
			executor, err = catalogSourceExecutor(c, ref, *admittedDefault)
			ok = err == nil
		}
		if !ok {
			return nil, nil, fmt.Errorf("仓库执行合同不完整")
		}
		binding, err = a.bindingForTask(executor)
		if err != nil {
			return nil, nil, err
		}
	}
	return v, binding, nil
}

func (a *App) resolveCatalogActivation(args cmdexec.Args) (*readLifecycleIntent, error) {
	v, binding, err := a.prepareCatalogActivation(args, nil)
	if err != nil {
		return nil, err
	}
	state := feature.LifecycleSummary{Phase: "requested", SourceID: v.ref.SourceID, Location: v.location, Repository: v.expectedIdentity}
	if v.owner != nil {
		state = a.lifecycleValue(v.owner, v.page, v.page.repo, "requested")
	}
	state.Operation = "catalog.activate"
	return &readLifecycleIntent{id: "catalog.activate", route: "catalog.activate", args: args, application: true, location: v.location, binding: binding, catalogActivation: v, state: state}, nil
}

func (a *App) catalogActivationValid(v *catalogActivationIntent) bool {
	if v == nil || a.closing || v.store == nil || a.catalog.store != v.store || v.sourceKey == "" || catalogActivationSourceKey(v.store.Snapshot(), v.ref) != v.sourceKey {
		return false
	}
	if v.placeholder != nil && !v.installed && (!a.sessions.Contains(v.placeholder) || v.placeholder.unavailable != v.placeholderSnapshot) {
		return false
	}
	return v.owner == nil || a.sessions.Contains(v.owner) && v.owner.pages.Contains(v.page) && v.owner.unavailable == nil
}

func (a *App) applyCatalogActivation(e *cmdexec.Execution) error {
	v := lifecycleOf(e).catalogActivation
	if !a.catalogActivationValid(v) {
		return fmt.Errorf("仓库来源已变化，请重新选择")
	}
	if v.owner != nil {
		if v.ready {
			return a.finishCatalogActivation(e)
		}
		p := v.page
		if !a.allowCommentPublication(v.owner, p) {
			return fmt.Errorf("评论输入尚未交接")
		}
		if !p.restoreParked() {
			saved := pageSnapshot(p)
			p.awaitRestore(&saved)
		}
		p.primaryJob.Stop()
		p.detailJob.Stop()
		p.statsJob.Stop()
		p.fileJob.Stop()
		a.restoreCommandPage(e, a.commands.activeTask, v.owner, p)
		return nil
	}
	a.taskNamed(&a.openJob, v.location, "open-repository", func(ctx context.Context) (func(), error) {
		prepared, err := historyread.Discover(ctx, v.location, v.expectedIdentity)
		if err != nil {
			return nil, err
		}
		return func() {
			if err := a.installCatalogActivation(e, prepared); err != nil {
				a.commandContentFailure(err)
			}
		}, nil
	})
	return nil
}

func (a *App) installCatalogActivation(e *cmdexec.Execution, prepared historyread.Repository) error {
	v := lifecycleOf(e).catalogActivation
	if !a.catalogActivationValid(v) || v.owner != nil || prepared.Repo == nil {
		return fmt.Errorf("仓库来源已变化，请重新选择")
	}
	beforeRead := lifecycleOf(e).state
	afterRead := a.lifecycleValue(nil, nil, prepared.Repo, "discovered")
	afterRead.SourceID = v.ref.SourceID
	afterRead.References, afterRead.Worktrees, afterRead.Stashes = len(prepared.Refs), len(prepared.Worktrees), len(prepared.Stashes)
	if !a.publishReadLifecycle(e, "repository.discovered", beforeRead, afterRead, func() {}) {
		return cmdkernel.ErrClosed
	}
	c := v.store.Snapshot()
	source := c.Entries[v.ref.EntryID].Sources[v.ref.SourceID]
	source.CanonicalIdentity, source.TargetObserved = prepared.Repo.Identity(), true
	if source.Local != nil {
		source.Local = &repocatalog.LocalLocation{Path: prepared.Repo.Path}
	} else {
		ssh := *source.SSH
		ssh.Path = prepared.Repo.Path
		source.SSH = &ssh
	}
	next := c.Clone()
	ref, err := next.RegisterObserved(source, []string{v.location, prepared.Repo.Location(), catalogSourceLocation(c, c.Entries[v.ref.EntryID].Sources[v.ref.SourceID])})
	if err != nil {
		return err
	}
	if cmdkernel.Key(c) != cmdkernel.Key(next) {
		if err := v.store.Update(c.Revision, nil, func(c *repocatalog.Catalog) error { *c = next.Clone(); return nil }); err != nil {
			e.Fail("catalog_save_failed", err.Error())
			return err
		}
		before := catalogClosureTarget(c, v.ref, e.Result.CommandID, "registered")
		after := catalogClosureTarget(v.store.Snapshot(), ref, e.Result.CommandID, "observed")
		if !a.publishReadModel(e, "catalog.source.observed", before, after, func() { a.navigator.dirty = true }) {
			return cmdkernel.ErrClosed
		}
	}
	v.ref = ref
	v.sourceKey = catalogActivationSourceKey(v.store.Snapshot(), ref)
	s := newRepositorySession(prepared)
	if entry := v.store.Snapshot().Entries[ref.EntryID]; entry.Managed {
		s.displayName = entry.Name
	}
	if v.saved != nil {
		a.restoreSession(s, *v.saved)
	}
	v.owner, v.page = s, s.current()
	v.emptySearch = v.page.kind == pagekind.Search && !restoreCodeSearch(pageSnapshot(v.page))
	before := a.lifecycleValue(nil, nil, nil, "closed")
	after := a.lifecycleValue(s, v.page, prepared.Repo, "installed")
	if !a.publishReadLifecycle(e, "repository.installed", before, after, func() {
		previous := a.current()
		continuous := v.focus == a.navigationFocus()
		a.installSessionState(s, v.location, false, false)
		v.installed = true
		if continuous && a.current() == s {
			v.focus = a.navigationFocus()
		}
		v.replacedForeground = previous == v.foreground && previous != nil && previous.unavailable != nil && !a.sessions.Contains(previous) && a.current() == s
		a.navigator.dirty = true
		a.forgetClosedCatalogReading(v.location)
	}) {
		return cmdkernel.ErrClosed
	}
	a.bindCommandRepository(s)
	a.loadModules(s)
	if v.page.restoreParked() {
		a.restoreCommandPage(e, a.commands.activeTask, s, v.page)
	} else {
		a.history(s, v.page, false)
	}
	return nil
}

func newRepositorySession(prepared historyread.Repository) *session {
	r := prepared.Repo
	p := newPage(r, "历史", pagekind.History)
	p.sidebar = p.sidebar.WithSort("名称")
	return &session{commandEpoch: historyCommandIdentity.Add(1), repo: r, refs: prepared.Refs, worktrees: prepared.Worktrees, stashes: prepared.Stashes, pages: workspacenav.Of(p), workPages: map[string]*page{r.Path: p}}
}

// Read completion coordinates its original activation and optional dismissal.
// Snapshot installation and merely invoking a handler cannot arm this step.
func (a *App) coordinateCatalogActivation(e *cmdexec.Execution) {
	if lifecycleOf(e) == nil || lifecycleOf(e).catalogActivation == nil || e.Kernel.Result.Error != nil {
		return
	}
	v := lifecycleOf(e).catalogActivation
	if v.settled || !a.catalogActivationValid(v) || v.page == nil {
		return
	}
	if !v.ready {
		for _, receipt := range e.Kernel.Result.Receipts {
			for _, effect := range receipt.Effects {
				if feature.LifecycleFact.In(effect.After) == nil || feature.LifecycleFact.In(effect.After).PageID != v.page.id {
					continue
				}
				body := bodyFact.In(effect.After)
				if body != nil && body.Status == "ready" || effect.Kind == "tag.loaded" || effect.Kind == "page.restored" && (v.emptySearch || v.page.kind == pagekind.Todo) {
					v.ready = true
				}
			}
		}
	}
	if v.ready && panelNavigationReady(v.page) {
		if err := a.finishCatalogActivation(e); err != nil {
			a.commandContentFailure(err)
		}
	}
}

func (a *App) finishCatalogActivation(e *cmdexec.Execution) error {
	v := lifecycleOf(e).catalogActivation
	if !a.catalogActivationValid(v) || !v.ready || !panelNavigationReady(v.page) {
		return fmt.Errorf("仓库阅读尚未完成")
	}
	v.settled = true
	foregroundMatches := a.current() == v.foreground && (v.foreground == nil || v.foreground.current() == v.origin)
	if v.installed && (v.foreground == nil || v.replacedForeground) && a.current() == v.owner {
		foregroundMatches = true
	}
	if v.focusCanceled || v.focus != a.navigationFocus() || !foregroundMatches || v.owner.current() != v.page {
		return nil
	}
	if a.current() != v.owner {
		if !a.allowCommentPublication(v.foreground, v.origin) {
			return fmt.Errorf("评论输入尚未交接")
		}
		var previous *gitread.Repo
		if a.current() != nil {
			previous = a.current().repo
		}
		before := a.lifecycleValue(a.current(), v.origin, previous, "open")
		after := a.lifecycleValue(v.owner, v.page, v.page.repo, "activated")
		if !a.publishReadLifecycle(e, "repository.activated", before, after, func() { a.selectRepository(v.owner); v.focus = a.navigationFocus() }) {
			return cmdkernel.ErrClosed
		}
		a.bindCommandRepository(v.owner)
	}
	if v.panelKey != "" && a.catalog.panel.Open && a.catalog.panelEpoch == v.panelEpoch && catalogPanelFact(a.catalog.panel.State, a.catalog.panel.Drafts, a.catalog.panel.ProfileDrafts, a.catalog.panelEpoch).Key == v.panelKey {
		a.coordinatePanelClose(e, "catalog")
	}
	return nil
}

// A later executed navigation owns focus even if it returns to the same page.
// Observe actual publications independently of logging/MRU. Older read results,
// queries, failed commands and this activation's own continuations cannot revoke
// its intent. The admission order and revocation are never persisted.
func (a *App) observeCatalogActivationSteering(current *cmdexec.Execution, receipt cmdkernel.Receipt) {
	steered := false
	for _, effect := range receipt.Effects {
		if b, z := workspaceFact.In(effect.Before), workspaceFact.In(effect.After); b != nil && z != nil {
			steered = steered || b.ActiveRepository != z.ActiveRepository || b.ActiveSourceID != z.ActiveSourceID || b.ActivePage != z.ActivePage
			continue
		}
		s, p := a.navigationEffectPage(effect.After)
		if s == nil || s != a.current() || p != s.current() || !a.navigationReadVisible(current) {
			continue
		}
		switch effect.Kind {
		case "history.selection.applied", "history.location.applied", "navigation.applied", "repository.worktree.applied", "page.created", "page.rebuilt", "page.body.ready", "repository.activated", "page.activated":
			steered = true
		}
	}
	if steered && len(a.pendingRestores) > 0 && a.restoreActive != "" {
		a.startupNavigated = true
		a.restoreActive = ""
	}
	if !steered {
		return
	}
	for _, e := range a.commands.executions {
		if e == current || e.Admission >= current.Admission || lifecycleOf(e) == nil || !e.Kernel.Running() {
			continue
		}
		if v := lifecycleOf(e).catalogActivation; v != nil {
			v.focusCanceled = true
		}
		if v := lifecycleOf(e).catalogWrite; v != nil {
			v.focusCanceled = true
		}
		if v := lifecycleOf(e).catalogSource; v != nil {
			v.focusCanceled = true
		}
	}
}
