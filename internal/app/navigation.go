package app

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"xggit/internal/gitread"
	"xggit/internal/graph"
)

// One trail per repository, shared by all its content tabs. Page pointers keep
// loaded view state alive; closing a tab explicitly removes its trail entries.
type visit struct {
	selectionRevision uint64
	historyGeneration uint64
	saved             *savedPage
	needsRestore      bool
	commits           []gitread.Commit
	query             gitread.Query
	start             int
	more              bool
	page              *page
	commit            gitread.Commit
	readingTarget
	selected []string
	cursor   string
	parent   int
}
type navigation struct {
	visits []visit
	index  int
}

func currentVisit(p *page) visit {
	v := visit{commits: p.commits, query: cloneUIQuery(p.query), start: p.historyStart, more: p.more, page: p, commit: p.commit, readingTarget: p.persistentTarget(), parent: p.parent}
	if view := p.comparisonInspection; view != nil {
		v.commit, v.parent = view.commit, view.saved.Parent
		v.selected = slices.Clone(view.saved.Selected)
		v.cursor = view.saved.Commit
		return v
	}
	v.cursor = historyGraphCursor(p)
	v.selectionRevision = p.selected.revision
	v.historyGeneration = p.historyJob.seq
	commits := p.commits
	if small, ok := smallHistorySelection(p, &p.selected.Selection); ok {
		commits = small
	}
	for _, commit := range commits {
		if p.selected.Has(commit.OID) {
			v.selected = append(v.selected, commit.OID)
		}
	}
	return v
}
func sameVisit(a, b visit) bool {
	return sameVisitTarget(a, b) && a.start == b.start && reflect.DeepEqual(filterQuery(a.query), filterQuery(b.query)) && reflect.DeepEqual(a.query.Tips, b.query.Tips) && reflect.DeepEqual(a.query.Exact, b.query.Exact)
}

func sameVisitTarget(a, b visit) bool {
	return a.page == b.page && (a.readingTarget.sameHeadScopedTarget(b.readingTarget) ||
		a.commit.OID == b.commit.OID && a.readingTarget == b.readingTarget)
}

func fillsUnloadedVisit(old, next visit) bool {
	return old.page == next.page && old.commit.OID == "" &&
		(old.readingTarget == (readingTarget{}) || old.readingTarget == next.readingTarget)
}

func visitAlreadyObserved(n *navigation, p *page) bool {
	if len(n.visits) == 0 || n.index < 0 || n.index >= len(n.visits) {
		return false
	}
	v := n.visits[n.index]
	sameWindow := len(v.commits) == len(p.commits) && v.more == p.more && v.historyGeneration == p.historyJob.seq && reflect.DeepEqual(v.query, p.query)
	if sameWindow && len(p.commits) > 0 {
		sameWindow = &v.commits[0] == &p.commits[0]
	}
	current := visit{page: p, commit: p.commit, readingTarget: p.persistentTarget()}
	if view := p.comparisonInspection; view != nil {
		current.commit = view.commit
	}
	return sameWindow && sameVisitTarget(v, current) && v.start == p.historyStart && v.selectionRevision == p.selected.revision && v.cursor == historyGraphCursor(p)
}

// Freeze the reading at the visit. Later changes to a hidden page must not
// leak into the saved trail when the workspace is captured.
func (n *navigation) freeze(v visit) visit {
	if v.page.repo == nil {
		return v
	}
	cold := v.saved != nil
	if !cold {
		snapshot := capturePage(v.page)
		snapshot.Inputs = nil
		v.saved = &snapshot
	}
	// A comparison can borrow a snapshot from another reading.
	if len(v.saved.Query.Tips) < largeVisitTips || v.page.comparisonInspection != nil {
		return v
	}
	var previous []string
	for i := len(n.visits) - 1; i >= 0; i-- {
		prior := &n.visits[i]
		if prior.page == v.page && prior.saved != nil && prior.saved.Path == v.saved.Path && len(prior.saved.Query.Tips) == len(v.saved.Query.Tips) {
			previous = prior.saved.Query.Tips
			break
		}
	}
	if cold {
		// During reopen a temporary stop can replace the last visit before
		// the history is ready. Do not let its independent tip list become
		// the source for every subsequent stop. Own the request headers
		// before rebinding them, leaving the restore source unchanged.
		if previous == nil {
			return v
		}
		snapshot := *v.saved
		if request := snapshot.RequestedQuery; request != nil {
			copy := *request
			snapshot.RequestedQuery = &copy
		}
		if failure := snapshot.FailedQuery; failure != nil {
			copy := *failure
			snapshot.FailedQuery = &copy
		}
		v.saved = &snapshot
	}
	v.saved.shareFrozenTips(previous)
	if slices.Equal(v.query.Tips, v.saved.Query.Tips) {
		v.query.Tips = v.saved.Query.Tips
	}
	return v
}

const largeVisitCommits = 2_000

// A different query already goes through the saved-page restore path in
// applyVisit. Keep its anchors and explicit selection, not the old traversal.
// Leave same-context visits warm and never require a new SSH read to go back.
func (n *navigation) releaseSupersededWindows(p *page) {
	if p.repo == nil || p.repo.Endpoint.Host != "" || !hasHistory(p) || p.restore != nil || p.restoreIdentity != nil || p.comparisonInspection != nil {
		return
	}
	for i := range n.visits {
		stop := &n.visits[i]
		if stop.page != p || stop.saved == nil || len(stop.commits) < largeVisitCommits || stop.saved.LoadedCount != len(stop.commits) {
			continue
		}
		if len(p.commits) != 0 && &stop.commits[0] == &p.commits[0] {
			continue
		}
		if stop.saved.PageID != p.id || stop.saved.Path != p.repo.Location() || stop.saved.Commit != stop.commit.OID || stop.saved.target() != stop.readingTarget {
			continue
		}
		if !navigationContextChanged(p, *stop) {
			continue
		}
		stop.commits = nil
		stop.commit = gitread.Commit{OID: stop.commit.OID}
		stop.needsRestore = true
	}
}

// Published commit slices are immutable. When revisiting a scope, let old
// stops share the newly installed window while retaining their own reading
// positions and selections. Skip incompatible ranges and summary formats
// before doing at most one full comparison on the owner thread.
func (n *navigation) shareWindow(v visit) {
	// An asynchronous command can still supply the origin captured before
	// the new query. Only the installed window may retire older ones.
	if len(v.commits) == len(v.page.commits) && (len(v.commits) == 0 || &v.commits[0] == &v.page.commits[0]) {
		n.releaseSupersededWindows(v.page)
	}
	if len(v.commits) == 0 || len(v.commits) > parkedHistoryCommits {
		return
	}
	for i := n.index; i >= 0; i-- {
		previous := &n.visits[i]
		if previous.page != v.page || len(previous.commits) != len(v.commits) {
			continue
		}
		old := &previous.commits[0]
		if old == &v.commits[0] {
			return
		}
		// Clearing a search and selecting all branches can alternate
		// full and summary windows for the very same set of IDs.
		last := len(v.commits) - 1
		if old.SummaryOnly != v.commits[0].SummaryOnly || old.OID != v.commits[0].OID ||
			previous.commits[last].OID != v.commits[last].OID {
			continue
		}
		if !gitread.EqualCommitWindows(previous.commits, v.commits) {
			return
		}
		for j := range n.visits {
			stop := &n.visits[j]
			if stop.page == v.page && len(stop.commits) == len(v.commits) && &stop.commits[0] == old {
				stop.commits = v.commits
			}
		}
		return
	}
}

func (n *navigation) replaceVisit(index int, v visit) {
	n.shareWindow(v)
	n.visits[index] = n.freeze(v)
}

func (n *navigation) push(v visit) {
	if v.page == nil {
		return
	}
	v = n.freeze(v)
	v.needsRestore = v.commits == nil && v.saved != nil
	if len(n.visits) > 0 {
		n.shareWindow(v)
		old := n.visits[n.index]
		if sameVisit(old, v) {
			n.visits[n.index] = v
			return
		}
		// Initial asynchronous loading fills the existing page entry.
		if fillsUnloadedVisit(old, v) {
			n.visits[n.index] = v
			return
		}
		// Forward visits may retain entire history windows through the backing array.
		clear(n.visits[n.index+1:])
		n.visits = n.visits[:n.index+1]
	}
	n.visits = append(n.visits, v)
	if len(n.visits) > 100 {
		n.visits[0] = visit{}
		n.visits = n.visits[1:]
	}
	n.index = len(n.visits) - 1
}
func (n *navigation) can(delta int) bool {
	return len(n.visits) > 0 && n.index+delta >= 0 && n.index+delta < len(n.visits)
}
func (n *navigation) remove(p *page) {
	out := n.visits[:0]
	index := -1
	for i, v := range n.visits {
		if v.page != p {
			out = append(out, v)
			if i <= n.index {
				index = len(out) - 1
			}
		}
	}
	// Clear tail pointers so closed tabs can be collected.
	clear(n.visits[len(out):])
	n.visits = out
	n.index = max(0, index)
}

// workPages is the explicit worktree-main registry; content kind is not a role.
// An additional ordinary history tab must never replace the primary slot.
func (s *session) isWorktreeMain(p *page) bool {
	if p == nil || p.repo == nil {
		return false
	}
	return s.workPages[p.repo.Path] == p || p.restore != nil && s.workPages[gitread.Placeholder(p.restore.Path).Path] == p
}

func (a *App) stepVisit(e *uiCommandExecution, s *session, delta int) error {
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
	if !s.pages.Contains(v.page) && v.page.restore != nil && v.page.restore.Path != v.page.repo.Location() {
		location, identity := v.page.restore.Path, s.repo.Identity()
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

func (a *App) applyVisit(e *uiCommandExecution, s *session, next int, v visit, verified *gitread.Repo) error {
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
		v.readingTarget.save(&snapshot)
		snapshot.Selected = append([]string(nil), v.selected...)
		destination := newPage(repo, p.title+" · "+a.tr("历史访问"), "revision")
		if p.kind != "history" {
			destination.kind = p.kind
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
	if p.kind == "compare" && v.saved != nil && v.saved.Kind == "compare" {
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
	s.locateJob.stop()
	if verified == nil {
		s.workJob.stop()
	}
	cancelResultOpen(s)
	p.historyJob.stop()
	if cold || !same {
		p.detailJob.stop()
		p.statsJob.stop()
		p.fileJob.stop()
		p.treeJob.stop()
	}
	var window *page
	if !cold && !same && hasHistory(p) {
		// Build geometry on an isolated model before entering the publication.
		window = &page{historyPageState: historyPageState{folds: maps.Clone(p.folds)}, repo: p.repo}
		restoreHistoryWindow(window, v)
		revealCommit(window, v.commit.OID)
	}
	before := a.lifecycleValue(s, s.current(), s.repo, "open")
	after := a.lifecycleValue(s, p, repo, "navigated")
	after.Revision = v.comparison.New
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
			copy.Inputs = captureInputs(p)
			copy.Sidebar = capturePageSidebar(p)
			copy.ReadingOptions = encodePageReadingOptions(p.readingOptions)
			copy.ReferenceMode = p.referenceMode
			copy.Included, copy.Hidden = cloneFlags(p.included), cloneFlags(p.hidden)
			copy.FailedQuery = failedQuery(p)
			copy.RequestedQuery = savedRequestedQuery(p)
			applyPageInputs(p, copy)
			p.restore = &copy
			return
		}
		if same {
			return
		}
		if window != nil {
			p.commits, p.query, p.historyFilters = window.commits, window.query, window.historyFilters
			p.historyStart, p.more = window.historyStart, window.more
			p.graph, p.canFold, p.folds = window.graph, window.canFold, window.folds
		}
		p.pendingDetailMode = nil
		p.installTarget(v.readingTarget)
		if comparisonReading != nil {
			p.mode = comparisonReading.Mode
			p.restoreFile = comparisonReading.CurrentPath
			p.restoreReading = comparisonReading
		}
		p.commit, p.parent = v.commit, v.parent
		p.comparisonInspection = nil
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
	if v.commit.OID != "" || v.comparison.New != "" || p.kind == "working" {
		a.readCommandDetail(a.commands.active, p)
	}
	return nil
}

func restoreHistoryWindow(p *page, v visit) {
	p.historyJob.stop()
	p.commits = v.commits
	p.query = cloneUIQuery(v.query)
	p.historyFilters = append([]gitread.HistoryFilter(nil), v.query.Filters...)
	p.queryPath, p.since, p.until = v.query.Path, v.query.Since, v.query.Until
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
	if !p.dynamicReferences() {
		return !reflect.DeepEqual(p.query.Tips, v.query.Tips)
	}
	if v.saved == nil {
		return false
	}
	current := cloneFilterState(p.appliedFilter)
	if current == nil {
		current = &filterState{ReferenceMode: p.referenceMode, Included: p.included, Hidden: p.hidden}
	}
	old := v.saved.AppliedFilter
	if old == nil {
		old = &filterState{ReferenceMode: v.saved.ReferenceMode, Included: v.saved.Included, Hidden: v.saved.Hidden}
	}
	return current.ReferenceMode != old.ReferenceMode || !reflect.DeepEqual(current.Included, old.Included) || !reflect.DeepEqual(current.Hidden, old.Hidden)
}
