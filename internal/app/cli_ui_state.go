package app

// Cross-feature coordination. Read the foreground view, permissions and current selection
// together.

import (
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/feature/cli"
	"xggit/internal/pagekind"
	"xggit/internal/sourceread"
)

type cliUIView = cli.View[UIHistoryWindow]
type cliViewFrame struct {
	a          *App
	owner      *session
	page       *page
	req        automation.Request
	view       automation.UIRequest
	scope      cli.Scope
	registered bool
	out        *cliUIView
}

func (a *App) cliViewToken(s *session, p *page) string {
	if !a.foregroundPage(s, p) {
		return ""
	}
	// Guard relative navigation against reusing a token after only the table
	// changed (a fold, comparison filter, gap read or inspection).
	rows := cli.ViewRows(p.hasComparisonTable(), hasHistory(p),
		func() string {
			return cli.ComparisonRows(p.historyListProjection().Key, p.compare.Find(), p.compare.Visiting())
		},
		func() string { return p.timeline.ReadingRowsToken(p.commandInstance) })
	return cli.ViewVersion{
		Scene: a.fileBodyScene(s, p), Document: a.fileBodyDocumentIdentity(p), Preview: p.Preview(),
		Side: p.displayedReading().Side, Commit: p.CommitID(), Selection: p.timeline.Selected().Revision(), Row: p.timeline.Row(),
		File: cli.VersionOf(p.fileJob.LoadStatus()), Detail: cli.VersionOf(p.detailJob.LoadStatus()), History: cli.VersionOf(p.primaryJob.LoadStatus()), Pending: p.detail.Next().Selected,
		Generation: p.files.Generation(), Options: p.files.Options(), Todo: p.todoListValue().Selected, Steering: a.automation.ui.Steering(),
		DetailsHidden: p.info.Hidden(), FilesHidden: p.files.Hidden(), Modal: a.workspaceModalOpen(),
	}.Token(rows)
}

func (a *App) cliPageDirectory(allowed func(int) bool) cli.PageDirectory {
	return cli.PageDirectory{Repositories: a.sessions.Len(), Selected: a.sessions.Index(),
		Current: func(i int) int {
			s := a.sessions.At(i)
			if s == nil || s.current() == nil {
				return -1
			}
			return s.pages.Index()
		},
		Allowed: allowed,
		Count:   func(i int) int { return a.sessions.At(i).pages.Len() },
		ID:      func(i, j int) string { return a.sessions.At(i).pages.At(j).ID() },
	}
}
func (a *App) cliUIPage(g cli.Scope, id string) (*session, *page, string) {
	dir := a.cliPageDirectory(func(i int) bool { return a.cliUIRepository(g, a.collaborationSpace(a.sessions.At(i))) })
	i, j, status := dir.ResolvePage(id)
	if i < 0 {
		return nil, nil, status
	}
	s := a.sessions.At(i)
	return s, s.pages.At(j), status
}

func (a *App) cliUIRepository(g cli.Scope, repo string) bool {
	return g.Active(repo, a.catalog.Store())
}

func (port cliViewPort) cliUIState(req automation.Request, r automation.UIRequest, g cli.Scope, registered bool) automation.Response {
	a := port.window
	s, p, status := a.cliUIPage(g, r.Page)
	v := cli.NewView[UIHistoryWindow](req, status)
	if p == nil {
		return cli.Response(v, true)
	}
	frame := cliViewFrame{a: a, owner: s, page: p, req: req, view: r, scope: g, registered: registered, out: &v}
	cliViewSummaries.Fill(&frame)
	return v.Response()
}

func cliDisplayedTarget(p *page) cli.ViewTarget {
	return p.displayedReading().ViewTarget
}

func (a *App) cliUIFocus(s *session, p *page) string {
	return cli.Focus(a.workspaceModalOpen(), func() (string, bool) {
		native, ok := p.fileBodyComponentPose()
		return native.Kind, ok && native.Focused
	})
}

func (a *App) cliUIRegions(instance, repo, view string, p *page) []cli.ViewTarget {
	return cli.Regions(instance, repo, view, p.Kind() == pagekind.Todo, p.info.Hidden(), p.hasSource(), p.hasDiff())
}

func (a *App) cliUISelection(instance, repo string, p *page) []cli.ViewTarget {
	native, ok := p.fileBodyComponentPose()
	if !ok {
		return []cli.ViewTarget{}
	}
	binding, err := a.cliSources().Default(repo)
	if err != nil || binding.Identity != p.repo.Identity() {
		return []cli.ViewTarget{}
	}
	return a.automation.references.SelectedTargets(instance, repo, binding, p.Preview(), p.cliReading().Selections(native.Reading),
		func() string { return a.fileBodyDocumentIdentity(p) }, func(span cli.Span) (sourceread.Reference, cli.ViewTarget, bool) {
			return cliSelectionReference(p, span)
		})
}

func cliSelectionReference(p *page, span cli.Span) (sourceread.Reference, cli.ViewTarget, bool) {
	return p.cliReading().SelectionReference(span, p.readingOnSide(span.Side).ViewTarget, func() string { return p.repo.Location() },
		func() (collaboration.Anchor, error) {
			return discussionContent(p).Line(span.Side, span.Start, span.End)
		})
}

func cliViewIdentity(f *cliViewFrame) {
	a := f.a
	s := f.owner
	p := f.page
	v := f.out
	v.Repository, v.Page, v.Kind = a.collaborationSpace(s), p.ID(), string(p.Kind())
	v.View = a.cliViewToken(s, p)
}

func cliViewReading(f *cliViewFrame) {
	p := f.page
	display := renderedDetailPage(p)
	f.out.ProjectReading(cli.ViewReading{
		Pending: detailTargetPending(p), Loading: display.loadingSnapshot, Source: display.hasSource(), Diff: display.hasDiff(),
		DisplayPath: display.CurrentPath(), DisplayCommit: display.CommitID(), Hidden: p.info.Hidden(), Todo: p.Kind() == pagekind.Todo,
		Commit: p.CommitID(), Old: p.Comparison().Old, New: p.Comparison().New, Scope: p.Scope(),
	}, func() cli.ViewTarget { return cliDisplayedTarget(display) }, func() string { return f.a.displayedFiles(f.owner, p).HighlightedPath })
}

func cliViewDiscussion(f *cliViewFrame) {
	if f.page.Kind() == pagekind.Todo && f.a.collaboration.store != nil {
		f.out.ProjectDiscussion(f.page.todoListValue().Selected, f.a.collaboration.store.PublicNumber)
	}
}

func cliViewStatus(f *cliViewFrame) {
	p := f.page
	f.out.ProjectStatus(f.owner.unavailable.Present(), p.detail.Next().Selected, p.primaryJob.LoadStatus(), p.detailJob.LoadStatus(), p.fileJob.LoadStatus(), func() bool { return p.sourceRefreshing() },
		func() bool { return p.restoreUnfinished() || p.detail.PlacePending() })
}

func cliViewSelection(f *cliViewFrame) {
	v := f.out
	v.ProjectSelection(f.view.Include, f.a.prefs.AutomationContentRead, f.page.info.Hidden(),
		func() []cli.ViewTarget { return f.a.cliUISelection(f.req.Instance, v.Repository, f.page) },
		func() []cli.ViewTarget { return f.a.cliUIRegions(f.req.Instance, v.Repository, v.View, f.page) })
}

func cliViewPanels(f *cliViewFrame) {
	p := f.page
	f.out.ProjectPanels(f.view.Include, p.files.Hidden(), p.info.Hidden(), p.Kind() == pagekind.Todo, p.notes.Open())
}

func cliViewFocus(f *cliViewFrame) {
	f.out.ProjectFocus(f.view.Include, func() string { return f.a.cliUIFocus(f.owner, f.page) })
}

func cliViewJobs(f *cliViewFrame) {
	p := f.page
	f.out.ProjectJobs(f.view.Include, p.hasComparisonTable(), hasHistory(p),
		func() *UIHistoryWindow { return p.displayedHistory().Window(p.Kind(), p.timeline, p.historyIndex) },
		func() (*UIHistoryWindow, string) { return historyWindow(p), p.primaryJob.Result },
		func() cli.PublicJobs {
			slots := p.jobRefs(f.owner)
			job := func(i int) cli.Job { return cli.Job{Name: slots[i].name, Loading: slots[i].job.Busy} }
			return cli.PublicJobs{History: job(pageHistorySlot), Detail: job(pageDetailSlot), Metadata: job(pageMetadataSlot), File: job(pageFileSlot)}
		})
}

func (f *cliViewFrame) access() cli.ViewAccess {
	return cli.ViewAccess{Include: f.view.Include, Local: f.req.Local, History: hasHistory(f.page), Comparison: f.page.hasComparisonTable(),
		Registered: f.registered, ContentRead: f.a.prefs.AutomationContentRead, Scope: f.scope}
}

func cliViewActions(f *cliViewFrame) {
	a, s, p := f.a, f.owner, f.page
	f.out.ProjectActions(f.access(),
		func() string { return a.cliShowAvailability(f.scope, f.registered) },
		func() string { return a.cliMarkSetAvailability(s, p, f.registered) },
		func() string { return a.cliUIFindAvailability(s, p, f.scope, f.registered) },
		func() bool { return p.historyFilter().Reading })
}

func cliViewSearch(f *cliViewFrame) {
	f.out.ProjectSearch(f.access(), func() cliUIFindView { return f.a.cliUIFindView(f.req.Instance, f.owner, f.page, f.scope, f.registered) },
		func(view cliUIFindView) cli.Data { return cliHistorySearch(f.owner, f.page, view) })
}

func cliViewMarks(f *cliViewFrame) {
	a := f.a
	s := f.owner
	p := f.page
	v := f.out
	v.MarkCount = cli.MarkItemCount(a.activeCLIMarks(s, p))
}
