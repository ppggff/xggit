package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/sourceaccess"
	"xggit/internal/workspacenav"
)

type catalogActivationIntent struct {
	source                     *catalog.Opening
	focus                      navigationFocus
	foreground, owner          *session
	placeholder                *session
	placeholderSnapshot        *savedSession
	origin, page               *page
	saved                      *savedSession
	window                     catalog.Showing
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

func (a *App) prepareCatalogActivation(args cmdexec.Args, admittedDefault *gitread.Executor) (*catalogActivationIntent, *gitread.Binding, error) {
	source, err := catalog.PrepareOpening(a.catalogHost(), args.Repository, args.ProjectionToken)
	if err != nil {
		return nil, nil, err
	}
	ref, registered := source.Reference(), source.Location()
	v := &catalogActivationIntent{source: source, foreground: a.current(), focus: a.navigationFocus()}
	if v.foreground != nil {
		v.origin = v.foreground.current()
	}
	v.window = a.catalog.Showing()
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
				v.saved = &saved
				source.Reopen(saved.Path)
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
			v.saved = &saved
			source.Reopen(saved.Path)
		}
	}
	if !v.ready && a.win == nil && a.uiPost == nil {
		return nil, nil, fmt.Errorf("此命令需要应用窗口")
	}
	var binding *gitread.Binding
	if !v.ready {
		executor, ok := a.catalogExecutor(registered)
		if admittedDefault != nil {
			executor, err = sourceaccess.Executor(a.catalog.Snapshot(), ref, *admittedDefault)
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
	state := feature.LifecycleSummary{Phase: "requested", SourceID: v.source.Reference().SourceID, Location: v.source.Location(), Repository: v.source.Expected()}
	if v.owner != nil {
		state = a.lifecycleValue(v.owner, v.page, v.page.repo, "requested")
	}
	state.Operation = catalog.ActivateCommand
	return &readLifecycleIntent{id: catalog.ActivateCommand, route: catalog.ActivateCommand, args: args, application: true, location: v.source.Location(), binding: binding, catalogActivation: v, state: state}, nil
}

func (a *App) catalogActivationValid(v *catalogActivationIntent) bool {
	if v == nil || !v.source.Holds(a.catalogHost()) {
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
	location, expected := v.source.Location(), v.source.Expected()
	a.taskNamed(&a.openJob, location, "open-repository", func(ctx context.Context) (func(), error) {
		prepared, err := historyread.Discover(ctx, location, expected)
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
	afterRead.SourceID = v.source.Reference().SourceID
	afterRead.References, afterRead.Worktrees, afterRead.Stashes = len(prepared.Refs), len(prepared.Worktrees), len(prepared.Stashes)
	if !a.publishReadLifecycle(e, "repository.discovered", beforeRead, afterRead, func() {}) {
		return cmdkernel.ErrClosed
	}
	found, err := v.source.Observed(e.Result.CommandID, catalogFound(prepared.Repo))
	if err != nil {
		return failCatalogWrite(e, err)
	}
	for _, effect := range found.Effects {
		if !a.publishReadModel(e, effect.Kind, effect.Before, effect.After, func() { a.navigator = a.navigator.WithDirty(true) }) {
			return cmdkernel.ErrClosed
		}
	}
	found.Install(a.catalogHost())
	s := newRepositorySession(prepared)
	if entry := a.catalog.Snapshot().Entries[v.source.Reference().EntryID]; entry.Managed {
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
		a.installSessionState(s, v.source.Location(), false, false)
		v.installed = true
		if continuous && a.current() == s {
			v.focus = a.navigationFocus()
		}
		v.replacedForeground = previous == v.foreground && previous != nil && previous.unavailable != nil && !a.sessions.Contains(previous) && a.current() == s
		a.navigator = a.navigator.WithDirty(true)
		a.forgetClosedCatalogReading(v.source.Location())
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
				body := feature.BodyFact.In(effect.After)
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
	if a.catalog.Untouched(v.window) {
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
