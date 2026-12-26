package app

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/graph"
	"xggit/internal/pagekind"
)

func currentVisit(p *page) visit {
	v := visit{commits: p.commits, query: cloneUIQuery(p.query), start: p.historyStart, more: p.more, page: p, commit: p.commit, ReadingTarget: p.persistentTarget(), parent: p.parent}
	if under, ok := p.compare.Visit(); ok {
		v.commit, v.parent = under.Commit, p.compared.Parent
		v.selected = slices.Clone(p.compared.Selected)
		v.cursor = under.Commit.OID
		return v
	}
	v.cursor = historyGraphCursor(p)
	v.selectionRevision = p.selected.Revision()
	v.historyGeneration = p.primaryJob.Seq
	commits := p.commits
	if small, ok := smallHistorySelection(p, &p.selected); ok {
		commits = small
	}
	for _, commit := range commits {
		if p.selected.Has(commit.OID) {
			v.selected = append(v.selected, commit.OID)
		}
	}
	return v
}

func visitAlreadyObserved(n *navigation, p *page) bool {
	if len(n.visits) == 0 || n.index < 0 || n.index >= len(n.visits) {
		return false
	}
	v := n.visits[n.index]
	sameWindow := len(v.commits) == len(p.commits) && v.more == p.more && v.historyGeneration == p.primaryJob.Seq && reflect.DeepEqual(v.query, p.query)
	if sameWindow && len(p.commits) > 0 {
		sameWindow = &v.commits[0] == &p.commits[0]
	}
	current := visit{page: p, commit: p.commit, ReadingTarget: p.persistentTarget()}
	if under, ok := p.compare.Visit(); ok {
		current.commit = under.Commit
	}
	return sameWindow && sameVisitTarget(v, current) && v.start == p.historyStart && v.selectionRevision == p.selected.Revision() && v.cursor == historyGraphCursor(p)
}

func (a *App) applyVisit(e *cmdexec.Execution, s *session, next int, v visit, verified *gitread.Repo) error {
	n := &s.navigation
	repo := v.page.repo
	if verified != nil {
		repo = verified
	}
	if v.needsRestore {
		v.query = cloneUIQuery(v.saved.Query)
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
		snapshot.Query = cloneUIQuery(v.query)
		snapshot.Commit = v.commit.OID
		saveTarget(&snapshot, v.ReadingTarget)
		snapshot.Selected = append([]string(nil), v.selected...)
		destination := newPage(repo, p.title+" · "+a.tr("历史访问"), pagekind.Revision)
		if p.kind != pagekind.History {
			destination.pageState = destination.withKind(p.kind)
		}
		snapshot.Kind, snapshot.PageID = destination.kind, destination.id
		applyPageInputs(destination, snapshot)
		a.initializePageReadingOptions(destination, p)
		p = destination
		v.page, v.saved, v.commits = p, &snapshot, nil
		v.needsRestore = true
		created = true
	}
	cold := v.needsRestore
	same := sameVisit(currentVisit(p), v)
	var comparisonReading *savedPage
	if p.kind == pagekind.Compare && v.saved != nil && v.saved.Kind == pagekind.Compare {
		comparisonReading = v.saved
		same = same && p.mode == comparisonReading.Mode && p.currentPath == comparisonReading.CurrentPath
	}
	var mainRepo *gitread.Repo
	if s.isWorktreeMain(p) {
		mainRepo = repo
	}
	opening, err := a.preparePageOpen(s, s.current(), pageOpenPlan{destination: p, create: created, activate: true, mainRepo: mainRepo})
	if err != nil {
		return err
	}
	s.locateJob.Stop()
	if verified == nil {
		s.workJob.Stop()
	}
	cancelResultOpen(s)
	p.primaryJob.Stop()
	if cold || !same {
		p.detailJob.Stop()
		p.statsJob.Stop()
		p.fileJob.Stop()
		p.treeJob.Stop()
	}
	var window *page
	if !cold && !same && hasHistory(p) {
		// Build geometry on an isolated model before entering the publication.
		window = &page{historyPageState: historyPageState{folds: maps.Clone(p.folds)}, pageState: pageState{repo: p.repo}}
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
		n.index = next
		if created {
			n.visits[next] = v
		}
		if cold {
			copy := *v.saved
			copy.PageID = p.id
			// Navigation restores a visit, never submits or replaces live drafts.
			copy.Inputs = p.savedInputs()
			copy.Sidebar = capturePageSidebar(p)
			copy.ReadingOptions = encodePageReadingOptions(p.readingOptions)
			copy.ReferenceMode = p.referenceMode
			copy.Included, copy.Hidden = cloneFlags(p.included), cloneFlags(p.hidden)
			copy.FailedQuery = failedQuery(p)
			copy.RequestedQuery = savedRequestedQuery(p)
			applyPageInputs(p, copy)
			p.awaitRestore(&copy)
			return
		}
		if same {
			return
		}
		if window != nil {
			p.commits, p.query = window.commits, window.query
			p.historyStart, p.more = window.historyStart, window.more
			p.graph, p.canFold, p.folds = window.graph, window.canFold, window.folds
		}
		p.retargetDetail(p.detail.next.selected)
		p.installTarget(v.ReadingTarget)
		if comparisonReading != nil {
			p.pageState = p.withMode(comparisonReading.Mode)
			p.reopenAt(comparisonReading)
		}
		p.pageState, p.parent = p.withCommit(v.commit), v.parent
		p.compare, p.compared = p.compare.WithoutVisit(), nil
		p.selected.Clear()
		p.row = -1
		p.hiddenGraphCursor = ""
		for _, id := range v.selected {
			p.selected.Add(id)
		}
		cursor := v.cursor
		if cursor == "" {
			cursor = v.commit.OID
		}
		remapHistoryGraphCursor(p, cursor)

		if p.row >= 0 {
			p.revealHistoryRow(p.row, 0)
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
	if v.commit.OID != "" || v.Comparison.New != "" || p.kind == pagekind.Working {
		a.readCommandDetail(a.commands.active, p)
	}
	return nil
}

func (a *App) stepVisit(e *cmdexec.Execution, s *session, delta int) error {
	n := &s.navigation
	if !n.can(delta) {
		return nil
	}
	next := n.index + delta
	v := n.visits[next]
	if v.page == nil || !s.pages.Contains(v.page) && !s.isWorktreeMain(v.page) {
		return fmt.Errorf("回访页面已关闭")
	}
	// A dormant main has only its saved location. Validate the linked worktree
	// inside this execution before moving the cursor or replacing the first slot.
	if !s.pages.Contains(v.page) && v.page.restoreParked() && v.page.restoreLocation() != v.page.repo.Location() {
		location, identity := v.page.restoreLocation(), s.repo.Identity()
		index, focus := n.index, a.navigationFocus()
		a.taskNamed(&s.workJob, location, "restore-worktree", func(ctx context.Context) (func(), error) {
			r, err := gitread.Open(ctx, location)
			if err != nil {
				return nil, err
			}
			if r.Location() != location || r.Identity() != identity {
				return nil, fmt.Errorf("工作树已不属于原仓库")
			}
			return func() {
				if !a.sessions.Contains(s) || a.navigationFocus() != focus || n.index != index || !n.can(delta) || n.visits[next].page != v.page || n.visits[next].saved != v.saved || s.workPages[r.Path] != v.page {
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
	p.primaryJob.Stop()
	p.commits = v.commits
	p.query = cloneUIQuery(v.query)
	p.historyStart = v.start
	p.more = v.more
	p.graph = graph.BuildIndexed(p.commits, p.folds)
	p.canFold = map[string]bool{}
	foldIndex := p.graph.FoldIndex(p.commits)
	for _, co := range p.commits {
		if len(co.Parents) == 2 {
			p.canFold[co.OID] = foldIndex.CanFold(co.OID)
		}
	}
}

// Visiting another query does not replace a live page's browsing context.
// Dynamic reference names define the scope; refreshed tip OIDs do not create a
// different scope. Fixed revisions and exact sets keep their object identities.
func navigationContextChanged(p *page, v visit) bool {
	if p == nil || !hasHistory(p) {
		return false
	}
	if !reflect.DeepEqual(filterQuery(p.query), filterQuery(v.query)) || !reflect.DeepEqual(p.query.Exact, v.query.Exact) {
		return true
	}
	current := p.appliedHistoryRange()
	if !current.dynamic() {
		return !reflect.DeepEqual(p.query.Tips, v.query.Tips)
	}
	if v.saved == nil {
		return false
	}
	old := p.savedHistoryRange(v.saved)
	return current.mode != old.mode || !maps.Equal(current.included, old.included) || !maps.Equal(current.hidden, old.hidden)
}
