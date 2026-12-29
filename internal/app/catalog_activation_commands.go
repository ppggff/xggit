package app

// Cross-feature coordination. Resolve a catalog activation to a live session and transfer its
// navigation trail.

import (
	"context"
	"fmt"
	"xggit/internal/feature/workspace"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/catalog"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

type catalogActivationIntent struct {
	source                     *catalog.Opening
	focus                      navigationFocus
	foreground, owner          *session
	placeholder                *session
	placeholderSnapshot        unavailableSession
	origin, page               *page
	saved                      *savedSession
	window                     catalog.Showing
	installed, ready, settled  bool
	emptySearch, focusCanceled bool
	replacedForeground         bool
}

// A shortened trail is local to the copy and never enters the workspace file.
func catalogReadingCopy() workspace.ReadingCopy[savedSession, savedPage] {
	return workspace.ReadingCopy[savedSession, savedPage]{
		Visits:     func(s savedSession) []savedPage { return s.Trail.Visits },
		WithVisits: func(s savedSession, visits []savedPage) savedSession { s.Trail.Visits = visits; return s },
		Fields: func(p *savedPage) workspace.VisitFields {
			return workspace.VisitFields{ID: p.PageID, Path: p.Path, Tips: p.visitTips(), Request: p.RequestedQuery != nil}
		},
		Omit: func(p *savedPage, applied bool) {
			if applied {
				p.Query.Tips = nil
			}
			if p.RequestedQuery != nil {
				requested := *p.RequestedQuery
				requested.Query.Tips = nil
				p.RequestedQuery = &requested
			}
		},
		Write: (*savedPage).installVisitTips,
	}
}
func cloneCatalogReading(reading savedSession) (savedSession, error) {
	return catalogReadingCopy().Clone(reading)
}

func (a *App) prepareCatalogActivation(args catalog.EntryRequest, admittedDefault *gitread.Executor) (*catalogActivationIntent, *gitread.Binding, error) {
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
	target, err := catalog.ActivationFor(a.catalogSessions(), ref,
		func(s *session) savedSession { return s.unavailable.Snapshot() },
		a.catalogReading, cloneCatalogReading)
	if err != nil {
		return nil, nil, err
	}
	v.owner, v.placeholder, v.saved = target.Owner, target.Placeholder, target.Saved
	if v.owner != nil {
		v.page = v.owner.current()
		v.ready = panelNavigationReady(v.page)
		v.emptySearch = emptySearchPage(v.page)
	}
	if v.placeholder != nil {
		v.placeholderSnapshot = v.placeholder.unavailable
	}
	if v.saved != nil {
		source.Reopen(v.saved.Path)
	}
	var binding *gitread.Binding
	if !v.ready {
		executor, resolveErr := catalog.OpeningExecutor(a.catalog.Store(), ref, registered, admittedDefault, a.win != nil || a.uiPost != nil, a.catalogExecutor)
		if resolveErr != nil {
			return nil, nil, resolveErr
		}
		binding, err = a.bindingForTask(executor)
		if err != nil {
			return nil, nil, err
		}
	}
	return v, binding, nil
}

func (h catalogHost) ActivateCatalogEntry(args catalog.EntryRequest) (feature.Intent[catalog.Host], error) {
	a := h.a
	v, binding, err := a.prepareCatalogActivation(args, nil)
	if err != nil {
		return nil, err
	}
	state := feature.LifecycleSummary{Phase: "requested", SourceID: v.source.Reference().SourceID, Location: v.source.Location(), Repository: v.source.Expected()}
	if v.owner != nil {
		state = a.lifecycleValue(v.owner, v.page, v.page.repo, "requested")
	}
	state.Operation = catalog.ActivateCommand
	work := &readLifecycleIntent{operation: (*App).applyCatalogActivation, id: catalog.ActivateCommand, route: catalog.ActivateCommand, application: true, location: v.source.Location(), binding: binding, catalogActivation: v, state: state}
	return coordinateRead[catalog.Host](a, work), nil
}

func (a *App) catalogActivationValid(v *catalogActivationIntent) bool {
	if v == nil || !v.source.Holds(a.catalogHost()) {
		return false
	}
	return catalog.ActivationCurrent(v.installed, v.placeholder, v.owner, v.page, a.sessions.Contains,
		func(s *session) bool { return s.unavailable.SameRecord(v.placeholderSnapshot) },
		func(s *session, p *page) bool { return s.pages.Contains(p) && !s.unavailable.Present() })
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
		p.stopPrimaryRead()
		p.stopDetailRead()
		p.stopStatsRead()
		p.stopFileRead()
		a.restoreCommandPage(e, a.commands.activeTask, v.owner, p)
		return nil
	}
	location, expected := v.source.Location(), v.source.Expected()
	a.taskNamed(a.repositoryOpenSlot(), location, "open-repository", func(ctx context.Context) (func(), error) {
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
	found, err := v.source.Observed(e.Result.CommandID, catalog.Discovery(prepared.Repo))
	if err != nil {
		return failCatalogWrite(e, err)
	}
	for _, effect := range found.Effects {
		if !a.publishReadModel(e, effect.Kind, effect.Before, effect.After, func() { a.invalidateNavigator() }) {
			return cmdkernel.ErrClosed
		}
	}
	found.Install(a.catalogHost())
	s := newRepositorySession(prepared)
	if entry := a.catalog.Snapshot().Entries[v.source.Reference().EntryID]; entry.Managed {
		s.installDisplayName(entry.Name)
	}
	if v.saved != nil {
		a.restoreSession(s, *v.saved)
	}
	v.owner, v.page = s, s.current()
	v.emptySearch = emptySearchPage(v.page)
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
		v.replacedForeground = previous == v.foreground && previous != nil && previous.unavailable.Present() && !a.sessions.Contains(previous) && a.current() == s
		a.invalidateNavigator()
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
				if feature.LifecycleFact.In(effect.After) == nil || feature.LifecycleFact.In(effect.After).PageID != v.page.ID() {
					continue
				}
				body := feature.BodyFact.In(effect.After)
				if body != nil && body.Status == "ready" || effect.Kind == "tag.loaded" || effect.Kind == "page.restored" && (v.emptySearch || v.page.Kind() == pagekind.Todo) {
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
		if b, z := workspace.WorkspaceFact.In(effect.Before), workspace.WorkspaceFact.In(effect.After); b != nil && z != nil {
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
	if !steered {
		return
	}
	a.steerStartup()
	for _, e := range a.commands.All() {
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

func emptySearchPage(p *page) bool {
	if p.Kind() != pagekind.Search {
		return false
	}
	saved := pageSnapshot(p)
	return !saved.savedSearch.ShouldRestore(saved.Inputs != nil)
}
