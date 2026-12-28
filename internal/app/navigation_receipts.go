package app

// Cross-feature coordination. Bind navigation results to the originating projection and
// consume each receipt once.

import (
	"encoding/json"
	"slices"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/workspace"

	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/refname"
)

// Runtime consumer cursor. Saved MRU/trails are snapshots, never rebuilt by
// feeding stored receipts back through this observer on startup.
type navigationProjection struct {
	through    uint64
	owner      *session
	origin     visit
	reading    *savedPage
	originUsed bool
	recent     map[string]bool
}

func navigationOf(e *cmdexec.Execution) *navigationProjection {
	return cmdexec.ValueOf[navigationProjection](e)
}

func (a *App) prepareNavigationProjection(e *cmdexec.Execution) {
	if !catalogClosureCommand(e.Result.CommandID) && selectionOf(e) == nil && locateOf(e) == nil && lifecycleOf(e) == nil && workspaceOf(e) == nil && tagOf(e) == nil && fileOf(e) == nil && !focusOf(e) && !staysOnPage(e) {
		return
	}
	n := &navigationProjection{owner: a.current(), recent: map[string]bool{}}
	if n.owner != nil && n.owner.current() != nil {
		n.origin = navigationSnapshot(n.owner.current())
		trail := n.owner.navigation
		if lifecycleOf(e) != nil && lifecycleOf(e).reading != nil && trail.Index() >= 0 && trail.Index() < trail.Len() &&
			sameVisit(trail.At(trail.Index()), n.origin) {
			n.reading = trail.At(trail.Index()).saved
		}
	}
	e.Attach(n)
	terminal := e.Kernel.OnTerminal
	e.Kernel.OnTerminal = func() {
		cmdexec.Detach[navigationProjection](e)
		if terminal != nil {
			terminal()
		}
	}
}

// All user-command MRU/trail writes enter here after an actual guarded swap.
// It is independent of operation recording, persistence budgets and UI paint.
func (a *App) consumeNavigationReceipt(e *cmdexec.Execution, r cmdkernel.Receipt) {
	n := navigationOf(e)
	if n == nil || r.ExecutionID != e.Result.RequestID || r.Sequence == 0 || r.Sequence <= n.through {
		return
	}
	n.through = r.Sequence
	for _, f := range r.Effects {
		s, p := a.navigationEffectPage(f.After)
		switch f.Kind {
		case "reading.applied":
			a.updateNavigationReading(n, s, p)
			continue
		case "reading.requested", "reading.failed":
			continue
		}
		if (f.Kind == "repository.installed" || f.Kind == "repository.reconfigured") && feature.LifecycleFact.In(f.After) != nil {
			location := feature.LifecycleFact.In(f.After).Location
			if location != "" && a.navigationReadVisible(e) {
				a.projectRecentRepo(n, location)
			}
		}
		if !a.foregroundPage(s, p) || s.undoRun.busy || !a.navigationReadVisible(e) {
			continue
		}
		switch f.Kind {
		case "history.selection.applied":
			a.projectTrail(n, s, p)
			if len(f.After.ObjectIDs) == 1 && p.CommitID() == f.After.ObjectIDs[0] && p.timeline.Selected().Len() == 1 && p.timeline.Selected().Has(p.CommitID()) {
				co := p.Commit()
				v := navCandidate{Kind: "commit", Target: co.OID, Title: co.Subject(), Owner: s, Common: p.repo.Identity(), Worktree: p.repo.Path}
				if locateOf(e) != nil && locateOf(e).refKind != "" {
					v.Kind = locateOf(e).refKind
					v.Target = locateOf(e).reference
					v.Title = refname.Label(v.Target)
				}
				a.projectRecent(n, v)
				a.installRecent(s, bookmark.Bookmark{Kind: "commit", Target: co.OID, Label: co.Subject()})
				if p.Kind() == pagekind.Revision {
					a.projectRecentPage(n, s, p)
				}
			}
		case "history.detail.ready":
			a.reconcileNavigationPage(p)
			if selectionOf(e) != nil && len(selectionOf(e).chosen) == 2 {
				a.projectComparison(n, s, p)
			}
		case "page.created", "page.rebuilt", "page.activated", "tag.page.created", "tag.page.activated", "tag.page.reused":
			a.projectTrail(n, s, p)
			if f.Kind == "page.rebuilt" && lifecycleOf(e) != nil && lifecycleOf(e).fixedFile != nil && len(f.After.ObjectIDs) == 1 && p.Kind() == pagekind.File && p.CommitID() == f.After.ObjectIDs[0] {
				co := p.Commit()
				a.projectRecent(n, navCandidate{Kind: "commit", Target: co.OID, Title: co.Subject(), Owner: s, Common: p.repo.Identity(), Worktree: p.repo.Path})
				a.installRecent(s, bookmark.Bookmark{Kind: "commit", Target: co.OID, Label: co.Subject()})
			}
			if f.Kind == "page.rebuilt" || f.Kind == "page.activated" || p.tagContent.Loaded() {
				a.projectReadingRecent(n, s, p)
			}
			// Search-result/selected-result pages can be fully prepared before creation.
			if f.Kind == "page.created" && (p.fileBody.Loaded() || p.hasDiff() || p.Kind() == pagekind.Revision && p.timeline.Len() > 0) {
				a.projectRecentPage(n, s, p)
			}
		case "repository.activated", "repository.installed", "repository.reconfigured":
			a.projectTrail(n, s, p)
			if f.Kind == "repository.activated" {
				a.projectRecent(n, navCandidate{Kind: "repo", Target: s.repo.Location(), Title: repoName(s), Owner: s, Common: s.repo.Identity(), Worktree: s.repo.Path})
			}
		case "repository.worktree.applied":
			a.projectTrail(n, s, p)
			a.projectRecent(n, navCandidate{Kind: "worktree", Target: s.repo.Path, Title: s.repo.Path, Owner: s, Common: s.repo.Identity(), Worktree: s.repo.Path})
		case "navigation.applied":
			// Back/forward changes the cursor itself; consuming it cannot append a new
			// visit, trim forward history or reorder MRU.
			a.reconcileNavigationPage(p)
		case "tag.loaded":
			a.reconcileNavigationPage(p)
			a.projectRecentPage(n, s, p)
		case "page.body.ready":
			if navigationRebuildOnly(e.Result.CommandID) || lifecycleOf(e) != nil && lifecycleOf(e).catalogSource != nil && !lifecycleOf(e).catalogSource.navigation {
				a.reconcileNavigationPage(p, true)
				continue
			}
			a.projectTrail(n, s, p)
			if feature.BodyFact.In(f.After) != nil {
				body := feature.BodyFact.In(f.After)
				if (body.Kind == "history" && p.Kind().Traits().ScopedHistory) || body.Kind == "blame" || body.Kind == "search" {
					a.projectRecentPage(n, s, p)
					if p.Kind().Traits().ByPath {
						revision, path := p.SourceRevision(), p.CurrentPath()
						if p.Kind() == pagekind.File && p.timeline.TipCount() > 0 {
							revision = p.timeline.Tip(0)
						}
						if p.Kind() == pagekind.File {
							path = p.timeline.Criteria().Path
						}
						a.installRecent(s, bookmark.Bookmark{Kind: string(p.Kind()), Target: revision, Path: path, Label: string(p.Kind()) + " · " + path})
					}
				}
				if body.Kind == "history" && historyread.FixedRevision(p.CommitID()) {
					a.installRecent(s, bookmark.Bookmark{Kind: "commit", Target: p.CommitID(), Label: p.CommitSubject()})
				}
				if body.Kind == "detail" && (e.Result.CommandID == "comparison.configure" || e.Result.CommandID == "comparison.swap") {
					a.projectComparison(n, s, p)
				}
			}
		default:
			if f.Kind == "page.restored" && hasHistory(p) {
				continue
			}
			// Reading/filter/graph facts can refresh an existing view snapshot without
			// being another navigation destination.
			a.reconcileNavigationPage(p)
		}
	}
}

// An asynchronous range result can update its page after navigation. Its
// appearance in the current tab does not turn that result into a new visit.
func (a *App) navigationReadVisible(e *cmdexec.Execution) bool {
	if v := locateOf(e); v != nil {
		return v.activate && v.focus == a.navigationFocus()
	}
	if v := lifecycleOf(e); v != nil {
		switch v.id {
		case "repo.open", "repo.ssh.open", "worktree.activate":
			return v.startFocus == a.navigationFocus() && (v.id != "worktree.activate" || v.activate)
		}
		if c := v.catalogActivation; c != nil {
			return !c.focusCanceled && c.focus == a.navigationFocus()
		}
	}
	if v := lifecycleOf(e); v != nil && (v.referenceScope != nil || v.id == "page.refresh") {
		return v.activate && v.startFocus == a.navigationFocus()
	}
	return true
}

func navigationRebuildOnly(id string) bool {
	switch id {
	case "catalog.edit", "page.refresh", "page.query.retry", "navigation.back", "navigation.forward", "history.load", "file.history.configure", "file.load":
		return true
	}
	d, ok := findCommand(id)
	return ok && d.form.rebuildOnly
}
func (a *App) navigationEffectPage(t cmdkernel.Target) (*session, *page) {
	repository, source, worktree, pageID := t.Owner.RepoIdentity, t.Owner.SourceID, t.Owner.Worktree, t.Owner.PageID
	if t.DestinationPageID != "" {
		pageID = t.DestinationPageID
	}
	if v := feature.LifecycleFact.In(t); v != nil {
		repository, source, worktree, pageID = v.Repository, v.SourceID, v.Worktree, v.PageID
	}
	if v := workspace.WorkspaceFact.In(t); v != nil {
		repository, source, pageID = v.ActiveRepository, v.ActiveSourceID, v.ActivePage
		worktree = ""
	}
	if repository == "" || pageID == "" {
		return nil, nil
	}
	for _, s := range a.sessions.All() {
		if s.unavailable.Present() {
			continue
		}
		for _, p := range s.pages.All() {
			if p.ID() != pageID || p.repo.Identity() != repository || worktree != "" && p.repo.Path != worktree {
				continue
			}
			if source != "" {
				ref, ok := a.catalogLookup(p.repo.Location())
				if !ok || ref.SourceID != source {
					continue
				}
			}
			return s, p
		}
	}
	return nil, nil
}
func (a *App) projectTrail(n *navigationProjection, s *session, p *page) {
	if !n.originUsed {
		n.originUsed = true
		if s.navigation.Len() == 0 && n.owner == s && n.origin.page != nil && s.pages.Contains(n.origin.page) {
			s.navigation = pushVisit(s.navigation, n.origin)
		}
	}
	s.navigation = pushVisit(s.navigation, navigationSnapshot(p))
}

// A cold saved page is already an applied tab destination. Preserve its saved
// target while loading instead of inventing an empty commit stop.
func navigationSnapshot(p *page) visit {
	v := currentVisit(p)
	saved := p.restoreSnapshot()
	if saved == nil {
		return v
	}
	copy := *saved
	v.saved = &copy
	v.restoreTarget(saved)
	v.query, v.start = saved.Query, saved.Query.Skip
	v.selected = slices.Clone(saved.Selected)
	v.cursor = saved.Commit
	if saved.Reading != nil && saved.Reading.HistoryCursor != "" {
		v.cursor = saved.Reading.HistoryCursor
	}
	return v
}

// An installed side or mode updates the exact visit that admitted it, even
// if focus moved. An eviction or intervening replacement retires that visit.
func (a *App) updateNavigationReading(origin *navigationProjection, s *session, p *page) {
	if s == nil || p == nil || s.undoRun.busy || origin.reading == nil || origin.owner != s ||
		origin.origin.page != p || p.restorePending() {
		return
	}
	n := s.navigation
	for i, v := range n.All() {
		if v.saved == origin.reading && sameVisit(v, origin.origin) {
			s.navigation = replaceVisit(n, i, currentVisit(p))
			return
		}
	}
}

func (a *App) reconcileNavigationPage(p *page, windowChanged ...bool) {
	s := a.sessionForPage(p)
	if !a.foregroundPage(s, p) || p.restorePending() {
		return
	}
	n := s.navigation
	if n.Len() == 0 {
		return
	} // No successful navigation to infer from a read.
	if n.Index() < 0 || n.Index() >= n.Len() {
		return
	}
	old := n.At(n.Index())
	if old.page != p {
		return
	}
	current := currentVisit(p)
	if old.Stop().Reconciles(current.Stop(), len(windowChanged) > 0 && windowChanged[0]) {
		// Progressive loads replace the first screen without pushing a
		// new stop. Also share the completed window on this path.
		s.navigation = replaceVisit(n, n.Index(), current)
	}
}
func (a *App) projectRecent(n *navigationProjection, v navCandidate) {
	b, ok := a.navigatorVisit(v)
	if !ok {
		return
	}
	data, _ := json.Marshal(b)
	key := "navigator:" + string(data)
	if n.recent[key] {
		return
	}
	n.recent[key] = true
	a.installNavigatorVisit(b)
}
func (a *App) projectRecentRepo(n *navigationProjection, path string) {
	key := "repository:" + path
	if n.recent[key] {
		return
	}
	n.recent[key] = true
	a.installRecentRepo(path)
}
func (a *App) projectRecentPage(n *navigationProjection, s *session, p *page) {
	a.projectRecent(n, navCandidate{Kind: "page", Owner: s, Page: p, Common: p.repo.Identity(), Worktree: p.repo.Path, Title: p.Title()})
}
func (a *App) projectReadingRecent(n *navigationProjection, s *session, p *page) {
	if p.Kind() == pagekind.History {
		if historyread.FixedRevision(p.CommitID()) {
			a.projectRecent(n, navCandidate{Kind: "commit", Target: p.CommitID(), Title: p.CommitSubject(), Owner: s, Common: p.repo.Identity(), Worktree: p.repo.Path})
		}
	} else {
		a.projectRecentPage(n, s, p)
	}
}
func (a *App) projectComparison(n *navigationProjection, s *session, p *page) {
	if p.Kind() == pagekind.Compare {
		a.projectRecentPage(n, s, p)
		return
	}
	if !historyread.FixedRevision(p.Comparison().Old) || !historyread.FixedRevision(p.Comparison().New) {
		return
	}
	q := a.comparisonVisitPage(p)
	a.projectRecentPage(n, s, q)
}

func (a *App) rememberExplicitComparison(p *page) {
	if a.commands.active == nil || a.commands.active.OperationKind != "compare-commits" || !historyread.FixedRevision(p.Comparison().Old) || !historyread.FixedRevision(p.Comparison().New) {
		return
	}
	for _, s := range a.sessions.All() {
		if s.current() == p && !s.undoRun.busy {
			q := a.comparisonVisitPage(p)
			a.rememberNavigator(navCandidate{Kind: "page", Owner: s, Page: q, Common: p.repo.Identity(), Worktree: p.repo.Path, Title: q.Title()})
			return
		}
	}
}
