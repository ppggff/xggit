package app

// Cross-feature coordination. Bind navigation results to the originating projection and
// consume each receipt once.

import (
	"iter"
	"xggit/internal/feature/catalog"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/body"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/workspace"
	"xggit/internal/gitread"
)

// Runtime consumer cursor. Saved MRU/trails are snapshots, never rebuilt by
// feeding stored receipts back through this observer on startup.
type navigationProjection struct {
	received navigator.Receipts
	owner    *session
	origin   visit
	reading  *savedPage
}

func navigationOf(e *cmdexec.Execution) *navigationProjection {
	return cmdexec.ValueOf[navigationProjection](e)
}

func (a *App) prepareNavigationProjection(e *cmdexec.Execution) {
	if !catalog.ClosureCommand(e.Result.CommandID) && selectionOf(e) == nil && locateOf(e) == nil && lifecycleOf(e) == nil && workspaceOf(e) == nil && tagOf(e) == nil && cmdexec.ValueOf[body.Selection](e) == nil && !focusOf(e) && !commandScope(e).Page {
		return
	}
	n := &navigationProjection{owner: a.current()}
	if n.owner != nil && n.owner.current() != nil {
		n.origin = navigationSnapshot(n.owner.current())
		trail := n.owner.navigation
		// The first destination can replace the very page that supplied
		// the origin. Freeze it while the header and the reading agree.
		// Only an accepted receipt may actually start the trail.
		if trail.Len() == 0 {
			n.origin = freezeVisit(trail, n.origin)
		}
		if lifecycleOf(e) != nil && lifecycleOf(e).reading != nil && trail.Index() >= 0 && trail.Index() < trail.Len() &&
			trail.At(trail.Index()).Stop().Same(n.origin.Stop()) {
			n.reading = trail.At(trail.Index()).Saved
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
	if n == nil || !n.received.Accept(e.Result.RequestID, r) {
		return
	}
	for _, f := range r.Effects {
		s, p := a.navigationEffectPage(f.After)
		switch f.Kind {
		case "reading.applied":
			a.updateNavigationReading(n, s, p)
			continue
		case "reading.requested", "reading.failed":
			continue
		}
		if location := navigator.InstalledRepository(f); location != "" && a.navigationReadVisible(e) {
			a.projectRecentRepo(n, location)
		}
		if !a.foregroundPage(s, p) || s.undoRun.progress.Busy() || !a.navigationReadVisible(e) {
			continue
		}
		life, selection := lifecycleOf(e), selectionOf(e)
		delivery := navigator.Delivery{
			Kind: p.Kind(), Commit: p.CommitID(), Command: e.Result.CommandID,
			SingleSelection: p.timeline.Selected().Len() == 1 && p.timeline.Selected().Has(p.CommitID()),
			Pair:            selection != nil && len(selection.chosen) == 2, TagLoaded: p.tagContent.Loaded(), History: hasHistory(p), ScopedRead: p.timeline.Len() > 0,
			FixedFile: life != nil && life.fixedFile != nil, PassiveSource: life != nil && life.catalogSource != nil && !life.catalogSource.navigation,
		}
		delivery.Project(f, func(id string) bool { d, ok := findCommand(id); return ok && d.form.rebuildOnly }, func() bool { return p.fileBody.Loaded() || p.hasDiff() }, func(step navigator.Consequence) {
			switch step {
			case navigator.PushDestination:
				a.projectTrail(n, s, p)
			case navigator.ReconcileReading:
				a.reconcileNavigationPage(p)
			case navigator.ReconcileWindow:
				a.reconcileNavigationPage(p, true)
			case navigator.RememberSelection, navigator.RememberCommit:
				kind, reference := "", ""
				if loc := locateOf(e); step == navigator.RememberSelection && loc != nil {
					kind, reference = loc.refKind, loc.reference
				}
				candidate, mark := navigator.CommitVisit[*session, *page](s, p.repo, p.Commit(), kind, reference)
				a.projectRecent(n, candidate)
				a.installRecent(s, mark)
			case navigator.RememberReading:
				a.projectReadingRecent(n, s, p)
			case navigator.RememberPage:
				a.projectRecentPage(n, s, p)
			case navigator.RememberComparison:
				a.projectComparison(n, s, p)
			case navigator.RememberRepository:
				a.projectRecent(n, navCandidate{Kind: "repo", Target: s.repo.Location(), Title: repoName(s), Owner: s, Common: s.repo.Identity(), Worktree: s.repo.Path})
			case navigator.RememberWorktree:
				a.projectRecent(n, navCandidate{Kind: "worktree", Target: s.repo.Path, Title: s.repo.Path, Owner: s, Common: s.repo.Identity(), Worktree: s.repo.Path})
			case navigator.BookmarkFile:
				a.installRecent(s, navigator.FileBookmark(p.Kind(), p.SourceRevision(), p.CurrentPath(), p.timeline.Criteria().Path, p.timeline.TipCount(), p.timeline.Tip))
			case navigator.BookmarkCommit:
				a.installRecent(s, bookmark.Bookmark{Kind: "commit", Target: p.CommitID(), Label: p.CommitSubject()})
			}
		})
	}
}

// An asynchronous range result can update its page after navigation. Its
// appearance in the current tab does not turn that result into a new visit.
func (a *App) navigationReadVisible(e *cmdexec.Execution) bool {
	var visibility navigator.Visibility[navigationFocus]
	if v := locateOf(e); v != nil {
		visibility.Locate, visibility.Activate, visibility.Start = true, v.activate, v.focus
	} else if v := lifecycleOf(e); v != nil {
		visibility.Command, visibility.Start, visibility.Activate = v.id, v.startFocus, v.activate
		visibility.Scope = v.referenceScope != nil
		if c := v.catalogActivation; c != nil {
			visibility.Catalog, visibility.Canceled, visibility.CatalogStart = true, c.focusCanceled, c.focus
		}
	}
	return visibility.Visible(a.navigationFocus)
}

func (a *App) navigationEffectPage(t cmdkernel.Target) (*session, *page) {
	var active *navigator.EffectAddress
	if v := workspace.WorkspaceFact.In(t); v != nil {
		active = &navigator.EffectAddress{Repository: v.ActiveRepository, Source: v.ActiveSourceID, PageID: v.ActivePage}
	}
	return navigator.EffectPage(navigator.AddressOf(t, active), a.sessions.All(), func(s *session) bool { return !s.unavailable.Present() },
		func(s *session) iter.Seq2[int, *page] { return s.pages.All() },
		func(p *page) (string, *gitread.Repo) { return p.ID(), p.repo }, a.navigatorSourceID)
}
func (a *App) projectTrail(n *navigationProjection, s *session, p *page) {
	if n.received.FirstDestination() {
		if n.owner == s && n.origin.Page != nil && s.pages.Contains(n.origin.Page) {
			if s.navigation.Len() == 0 {
				s.navigation = pushVisit(s.navigation, n.origin)
			} else {
				s.navigation = navigator.Leaving(s.navigation, n.origin.Page, p, departingViewport)
			}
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
	return v.Captured(*saved, visitReading(saved))
}

// An installed side or mode updates the exact visit that admitted it, even
// if focus moved. An eviction or intervening replacement retires that visit.
func (a *App) updateNavigationReading(origin *navigationProjection, s *session, p *page) {
	if s == nil || p == nil || s.undoRun.progress.Busy() || origin.reading == nil || origin.owner != s ||
		origin.origin.Page != p || p.restorePending() {
		return
	}
	n := s.navigation
	for i, v := range n.All() {
		if v.Saved == origin.reading && v.Stop().Same(origin.origin.Stop()) {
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
	if old.Page != p {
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
	if b, ok := a.navigatorVisit(v); ok && n.received.FirstVisit(b) {
		a.installNavigatorVisit(b)
	}
}
func (a *App) projectRecentRepo(n *navigationProjection, path string) {
	if n.received.FirstRepository(path) {
		a.installRecentRepo(path)
	}
}
func (a *App) projectRecentPage(n *navigationProjection, s *session, p *page) {
	a.projectRecent(n, navCandidate{Kind: "page", Owner: s, Page: p, Common: p.repo.Identity(), Worktree: p.repo.Path, Title: p.Title()})
}
func (a *App) projectReadingRecent(n *navigationProjection, s *session, p *page) {
	reading := navigator.LoadedReading{Kind: p.Kind(), Commit: p.CommitID(), Subject: p.CommitSubject(), Title: p.Title(), Repository: p.repo}
	if candidate, ok := navigator.ReadingCandidate(reading, s, p); ok {
		a.projectRecent(n, candidate)
	}
}
func (a *App) projectComparison(n *navigationProjection, s *session, p *page) {
	if q, ok := navigator.ComparisonPage(p.Kind(), p.Comparison(), p, a.comparisonVisitPage); ok {
		a.projectRecentPage(n, s, q)
	}
}

func (a *App) rememberExplicitComparison(p *page) {
	if a.commands.active == nil || !navigator.ExplicitComparison(a.commands.active.OperationKind, p.Comparison()) {
		return
	}
	for _, s := range a.sessions.All() {
		if s.current() == p && !s.undoRun.progress.Busy() {
			q := a.comparisonVisitPage(p)
			a.rememberNavigator(navCandidate{Kind: "page", Owner: s, Page: q, Common: p.repo.Identity(), Worktree: p.repo.Path, Title: q.Title()})
			return
		}
	}
}
