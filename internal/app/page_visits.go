package app

// Cross-feature coordination. Revisit a page and restore its history window without
// duplicating the current visit.

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func currentVisit(p *page) visit {
	v := visit{commits: p.timeline.Series(), query: p.timeline.Query(), start: p.timeline.Start(), more: p.timeline.More(), page: p, commit: p.Commit(), ReadingTarget: p.persistentTarget(), parent: p.info.Parent()}
	if under, ok := p.compare.Visit(); ok {
		v.commit, v.parent = under.Commit, p.compared.Parent
		v.selected = slices.Clone(p.compared.Selected)
		v.cursor = under.Commit.OID
		return v
	}
	v.cursor = historyGraphCursor(p)
	v.selectionRevision = p.timeline.Selected().Revision()
	v.historyGeneration = p.primaryJob.Seq
	v.selected = p.selectedProjection().SelectedIDs()
	return v
}

func visitAlreadyObserved(n *navigation, p *page) bool {
	if n.Len() == 0 || n.Index() < 0 || n.Index() >= n.Len() {
		return false
	}
	v := n.At(n.Index())
	sameWindow := v.commits.Len() == p.timeline.Len() && v.more == p.timeline.More() && v.historyGeneration == p.primaryJob.Seq && reflect.DeepEqual(v.query, p.timeline.Query())
	if sameWindow && p.timeline.Len() > 0 {
		sameWindow = v.commits.Key() == p.timeline.CommitKey()
	}
	current := visit{page: p, commit: p.Commit(), ReadingTarget: p.persistentTarget()}
	if under, ok := p.compare.Visit(); ok {
		current.commit = under.Commit
	}
	return sameWindow && sameVisitTarget(v, current) && v.start == p.timeline.Start() && v.selectionRevision == p.timeline.Selected().Revision() && v.cursor == historyGraphCursor(p)
}

func (a *App) applyVisit(e *cmdexec.Execution, s *session, next int, v visit, verified *gitread.Repo) error {
	repo := v.page.repo
	if verified != nil {
		repo = verified
	}
	if v.needsRestore {
		v.query = v.saved.Query.Clone()
		v.restoreTarget(v.saved)
		v.selected = append([]string(nil), v.saved.Selected...)
	}
	p := v.page
	created := false
	if navigationContextChanged(p, v) {
		snapshot := capturePage(p)
		if v.saved != nil {
			snapshot = *v.saved
		}
		snapshot.Query = v.query.Clone()
		snapshot.Commit = v.commit.OID
		saveTarget(&snapshot, v.ReadingTarget)
		snapshot.Selected = append([]string(nil), v.selected...)
		destination := newPage(repo, p.Title()+" · "+a.tr("历史访问"), pagekind.Revision)
		if p.Kind() != pagekind.History {
			destination.installPageState(destination.WithKind(p.Kind()))
		}
		snapshot.Kind, snapshot.PageID = destination.Kind(), destination.ID()
		applyPageInputs(destination, snapshot)
		a.initializePageReadingOptions(destination, p)
		p = destination
		v.page, v.saved, v.commits = p, &snapshot, history.Series{}
		v.needsRestore = true
		created = true
	}
	cold := v.needsRestore
	same := sameVisit(currentVisit(p), v)
	var comparisonReading *savedPage
	if p.Kind() == pagekind.Compare && v.saved != nil && v.saved.Kind == pagekind.Compare {
		comparisonReading = v.saved
		same = same && p.Mode() == comparisonReading.Mode && p.CurrentPath() == comparisonReading.CurrentPath
	}
	var mainRepo *gitread.Repo
	if s.isWorktreeMain(p) {
		mainRepo = repo
	}
	opening, err := a.preparePageOpen(s, s.current(), pageOpenPlan{destination: p, create: created, activate: true, mainRepo: mainRepo})
	if err != nil {
		return err
	}
	s.stopLocateRead()
	if verified == nil {
		s.workJob.Stop()
	}
	cancelResultOpen(s)
	p.stopPrimaryRead()
	if cold || !same {
		p.stopDetailRead()
		p.stopStatsRead()
		p.stopFileRead()
		p.stopTreeRead()
	}
	var window *page
	if !cold && !same && hasHistory(p) {
		// Build geometry on an isolated model before entering the publication.
		window = pageProjection(p.repo, pages.State{})
		window.installTimeline(history.State{}.WithFolds(maps.Clone(p.timeline.Folds())))
		restoreHistoryWindow(window, v)
		revealCommit(window, v.commit.OID)
	}
	before := a.lifecycleValue(s, s.current(), s.repo, "open")
	after := a.lifecycleValue(s, p, repo, "navigated")
	after.Revision = v.Comparison.New
	if after.Revision == "" {
		after.Revision = v.commit.OID
	}
	if !same {
		after.Path = ""
	}
	if cold {
		after.Revision = v.saved.SourceRev
		if after.Revision == "" {
			after.Revision = v.saved.Comparison.New
		}
		after.Path = v.saved.CurrentPath
	}
	if !a.publishReadLifecycle(e, "navigation.applied", before, after, func() {
		opening.install()
		s.navigation = s.navigation.AtIndex(next)
		if created {
			s.navigation = s.navigation.Replaced(next, v)
		}
		if cold {
			copy := *v.saved
			copy.PageID = p.ID()
			// Navigation restores a visit, never submits or replaces live drafts.
			copy.Inputs = p.savedInputs()
			copy.Sidebar = capturePageSidebar(p)
			copy.ReadingOptions = pages.SaveReadingOptions(p.readingOptions)
			copy.ReferenceMode = p.timeline.ReferenceMode()
			copy.Included, copy.Hidden = cloneFlags(p.timeline.Included()), cloneFlags(p.timeline.Hidden())
			copy.FailedQuery = failedQuery(p)
			copy.RequestedQuery = p.queries.SavedRequest()
			applyPageInputs(p, copy)
			p.awaitRestore(&copy)
			return
		}
		if same {
			return
		}
		if window != nil {
			p.installTimeline(p.timeline.WithRowsOf(window.timeline).WithQuery(window.timeline.Query()))
			p.installTimeline(p.timeline.WithStart(window.timeline.Start()).WithMore(window.timeline.More()))
			p.installTimeline(p.timeline.WithCanFold(window.timeline.CanFold()).WithFolds(window.timeline.Folds()))
		}
		p.installPendingDetail(p.detail.Retarget(p.detail.Next().Selected))
		p.installTarget(v.ReadingTarget)
		if comparisonReading != nil {
			p.installPageState(p.WithMode(comparisonReading.Mode))
			p.reopenAt(comparisonReading)
		}
		p.installPageState(p.WithCommit(v.commit))
		p.installDetailState(p.info.WithParent(v.parent))
		p.endVisit()
		p.installTimeline(p.timeline.Clearing())
		p.installTimeline(p.timeline.WithRow(-1))
		p.installTimeline(p.timeline.WithHiddenCursor(""))
		for _, id := range v.selected {
			p.installTimeline(p.timeline.Adding(id))
		}
		cursor := v.cursor
		if cursor == "" {
			cursor = v.commit.OID
		}
		remapHistoryGraphCursor(p, cursor)

		if p.timeline.Row() >= 0 {
			p.revealVisitedCommit()
		}
	}) {
		return nil
	}
	if s.isWorktreeMain(p) {
		a.loadModules(s)
	}
	if cold {
		a.restoreCommandPage(e, a.commands.activeTask, s, p)
		return nil
	}
	if same {
		return nil
	}
	if v.commit.OID != "" || v.Comparison.New != "" || p.Kind() == pagekind.Working {
		a.readCommandDetail(a.commands.active, p)
	}
	return nil
}

func (a *App) stepVisit(e *cmdexec.Execution, s *session, delta int) error {
	n := &s.navigation
	if !n.Can(delta) {
		return nil
	}
	next := n.Index() + delta
	v := n.At(next)
	if v.page == nil || !s.pages.Contains(v.page) && !s.isWorktreeMain(v.page) {
		return fmt.Errorf("回访页面已关闭")
	}
	// A dormant main has only its saved location. Validate the linked worktree
	// inside this execution before moving the cursor or replacing the first slot.
	if !s.pages.Contains(v.page) && v.page.restoreParked() && v.page.restoreLocation() != v.page.repo.Location() {
		location, identity := v.page.restoreLocation(), s.repo.Identity()
		index, focus := n.Index(), a.navigationFocus()
		a.taskNamed(&s.workJob, location, "restore-worktree", func(ctx context.Context) (func(), error) {
			r, err := gitread.Open(ctx, location)
			if err != nil {
				return nil, err
			}
			if r.Location() != location || r.Identity() != identity {
				return nil, fmt.Errorf("工作树已不属于原仓库")
			}
			return func() {
				if !a.sessions.Contains(s) || a.navigationFocus() != focus || n.Index() != index || !n.Can(delta) || n.At(next).page != v.page || n.At(next).saved != v.saved || s.workPages[r.Path] != v.page {
					a.commandContentFailure(fmt.Errorf("回访目标已变化"))
					return
				}
				if err := a.applyVisit(e, s, next, v, r); err != nil {
					a.commandContentFailure(err)
				}
			}, nil
		})
		return nil
	}
	return a.applyVisit(e, s, next, v, nil)
}

func restoreHistoryWindow(p *page, v visit) {
	p.stopPrimaryRead()
	p.installTimeline(p.timeline.WithSeries(v.commits))
	p.installTimeline(p.timeline.WithQuery(v.query))
	p.installTimeline(p.timeline.WithStart(v.start))
	p.installTimeline(p.timeline.WithMore(v.more))
	p.installTimeline(p.timeline.Rebuilt(p.timeline.Folds()))
	p.installTimeline(p.timeline.WithCanFold(map[string]bool{}))
	foldIndex := p.timeline.FoldIndex()
	{
		nextCanFold := p.timeline.CanFold()
		for _, co := range p.timeline.Commits() {
			if len(co.Parents) == 2 {
				nextCanFold[co.OID] = foldIndex.CanFold(co.OID)
			}
		}
		p.installTimeline(p.timeline.WithCanFold(nextCanFold))
	}

}

// Visiting another query does not replace a live page's browsing context.
// Dynamic reference names define the scope; refreshed tip OIDs do not create a
// different scope. Fixed revisions and exact sets keep their object identities.
func navigationContextChanged(p *page, v visit) bool {
	if p == nil || !hasHistory(p) {
		return false
	}
	if !reflect.DeepEqual(filterQuery(p.timeline.Query()), filterQuery(v.query)) || !reflect.DeepEqual(p.timeline.Query().Exact, v.query.Exact) {
		return true
	}
	current := p.appliedHistoryRange()
	if !current.Dynamic() {
		return !reflect.DeepEqual(p.timeline.Tips(), v.query.Tips)
	}
	if v.saved == nil {
		return false
	}
	old := p.savedHistoryRange(v.saved)
	return !current.SameScope(old.Range)
}

func (s *session) removeVisitedPage(p *page) { s.navigation = s.navigation.WithoutPage(p) }

func (s *session) inheritVisits(old *session) { s.navigation = old.navigation }
