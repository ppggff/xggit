package app

// Cross-feature coordination. Revisit a page and restore its history window without
// duplicating the current visit.

import (
	"context"
	"fmt"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func currentVisit(p *page) visit {
	v := visit{Commits: p.timeline.Series(), Query: p.timeline.Query(), Start: p.timeline.Start(), More: p.timeline.More(), Page: p, Commit: p.Commit(), ReadingTarget: p.persistentTarget(), Parent: p.info.Parent()}
	if under, ok := p.compare.Visit(); ok {
		return v.WithComparison(under.Commit, p.compared.Parent, p.compared.Selected)
	}
	v.Cursor = historyGraphCursor(p)
	v.SelectionRevision = p.timeline.Selected().Revision()
	v.HistoryGeneration = p.primaryJob.Seq
	v.Selected = p.selectedProjection().SelectedIDs()
	return v
}

func visitAlreadyObserved(n *navigation, p *page) bool {
	index, ok := n.IndexAt(0)
	if !ok {
		return false
	}
	v := n.At(index)
	commit := p.CommitID()
	if under, ok := p.compare.Visit(); ok {
		commit = under.Commit.OID
	}
	current := navigator.Stop[*page]{Page: p, Commit: commit, Target: p.persistentTarget(), Start: p.timeline.Start(), Query: p.timeline.Query()}
	return v.Observed(current, v.Commits.SameStorage(p.timeline.Series()), p.timeline.More(), p.primaryJob.Seq, p.timeline.Selected().Revision(), historyGraphCursor(p))
}

func (a *App) applyVisit(e *cmdexec.Execution, s *session, next int, v visit, verified *gitread.Repo) error {
	repo := v.Page.repo
	if verified != nil {
		repo = verified
	}
	if v.NeedsRestore {
		v = v.Restored(visitReading(v.Saved))
	}
	p := v.Page
	created := false
	if navigationContextChanged(p, v) {
		snapshot := capturePage(p)
		if v.Saved != nil {
			snapshot = *v.Saved
		}
		snapshot.Query = v.Query.Clone()
		snapshot.Commit = v.Commit.OID
		saveTarget(&snapshot, v.ReadingTarget)
		snapshot.Selected = append([]string(nil), v.Selected...)
		destination := newPage(repo, p.Title()+" · "+a.tr("历史访问"), pagekind.Revision)
		if kind := navigator.VisitKind(p.Kind()); kind != pagekind.Revision {
			destination.installPageState(destination.WithKind(kind))
		}
		snapshot.Kind, snapshot.PageID = destination.Kind(), destination.ID()
		applyPageInputs(destination, snapshot)
		a.initializePageReadingOptions(destination, p)
		p = destination
		v = v.InPage(p, &snapshot)
		created = true
	}
	plan := v.Return(currentVisit(p).Stop(), p.Kind(), p.Mode(), p.CurrentPath(), hasHistory(p), func(saved *savedPage) navigator.SavedView {
		return navigator.SavedView{Kind: saved.Kind, Mode: saved.Mode, Path: saved.CurrentPath}
	})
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
	window := restoreHistoryWindow(p, v, plan)
	before := a.lifecycleValue(s, s.current(), s.repo, "open")
	after := a.lifecycleValue(s, p, repo, "navigated")
	after = v.Outcome(after, plan, func(saved *savedPage) navigator.SavedLocation {
		return navigator.SavedLocation{Revision: saved.SourceRev, Comparison: saved.Comparison.New, Path: saved.CurrentPath}
	})
	if !a.publishReadLifecycle(e, "navigation.applied", before, after, func() {
		trail := navigator.Leaving(s.navigation, s.current(), p, departingViewport)
		opening.install()
		s.navigation = trail.AtIndex(next)
		if created {
			s.navigation = s.navigation.Replaced(next, v)
		}
		if plan.Cold {
			copy := *v.Saved
			copy.PageID = p.ID()
			// Navigation restores a visit, never submits or replaces live drafts.
			copy.Inputs = p.savedInputs()
			copy.Sidebar = capturePageSidebar(p)
			copy.ReadingOptions = pages.SaveReadingOptions(p.readingOptions)
			copy.ReferenceMode = p.timeline.ReferenceMode()
			copy.Included, copy.Hidden = history.ActiveFlags(p.timeline.Included()), history.ActiveFlags(p.timeline.Hidden())
			copy.FailedQuery = failedQuery(p)
			copy.RequestedQuery = p.queries.SavedRequest()
			applyPageInputs(p, copy)
			p.awaitRestore(&copy)
			return
		}
		if plan.Same {
			// One loaded page can represent several visits to different lines.
			if docs, ok := visitDocuments(p, v.Saved); ok {
				p.installReadingPosition(docs.Revisit(p.fileBody, p.bodyViewport, p.bodySurface()))
			}
			return
		}
		if plan.BuildWindow {
			p.installTimeline(p.timeline.WithVisitWindow(window))
		}
		p.installPendingDetail(p.detail.Retarget(p.detail.Next().Selected))
		p.installTarget(v.ReadingTarget)
		if plan.Comparison {
			p.installPageState(p.WithMode(v.Saved.Mode))
			p.reopenAt(v.Saved)
		}
		p.installPageState(p.WithCommit(v.Commit))
		p.installDetailState(p.info.WithParent(v.Parent))
		p.endVisit()
		p.installTimeline(p.timeline.WithVisitSelection(v.Selected, v.Cursor, v.Commit.OID))
		p.revealVisitedCommit()
	}) {
		return nil
	}
	if s.isWorktreeMain(p) {
		a.loadModules(s)
	}
	if plan.Cold {
		a.restoreCommandPage(e, a.commands.activeTask, s, p)
		return nil
	}
	if plan.ReadDetail {
		a.readCommandDetail(a.commands.active, p)
	}
	return nil
}

func (a *App) stepVisit(e *cmdexec.Execution, s *session, delta int) error {
	n := &s.navigation
	next, ok := n.IndexAt(delta)
	if !ok {
		return nil
	}
	v := n.At(next)
	check, err := v.Worktree(s.pages.Contains, s.isWorktreeMain, (*page).restoreParked, func(p *page) (string, string, string) {
		return p.restoreLocation(), p.repo.Location(), s.repo.Identity()
	})
	if err != nil {
		return err
	}
	if check.Verify {
		index, focus := n.Index(), a.navigationFocus()
		a.taskNamed(&s.workJob, check.Location, "restore-worktree", func(ctx context.Context) (func(), error) {
			r, err := check.Open(ctx)
			if err != nil {
				return nil, err
			}
			return func() {
				if !a.sessions.Contains(s) || a.navigationFocus() != focus || !v.CurrentStep(*n, index, delta, s.workPages[r.Path]) {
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

// Stop the original tasks in their publication order. The replacement
// rows stay detached until the lifecycle guard accepts the visit.
func restoreHistoryWindow(p *page, v visit, plan navigator.ReturnPlan) history.State {
	p.stopPrimaryRead()
	if plan.CancelDetails() {
		p.stopDetailRead()
		p.stopStatsRead()
		p.stopFileRead()
		p.stopTreeRead()
	}
	if !plan.BuildWindow {
		return history.State{}
	}
	return p.timeline.VisitWindow(v.Commits, v.Query, v.Start, v.More, v.Commit.OID)
}

// Visiting another query does not replace a live page's browsing context.
// Dynamic reference names define the scope; refreshed tip OIDs do not create a
// different scope. Fixed revisions and exact sets keep their object identities.
func navigationContextChanged(p *page, v visit) bool {
	if p == nil || !hasHistory(p) {
		return false
	}
	return p.timeline.VisitChanged(v.Query, p.Kind() == pagekind.File, func() (history.Range, bool) {
		if v.Saved == nil {
			return history.Range{}, false
		}
		return p.savedHistoryRange(v.Saved), true
	})
}

func (s *session) removeVisitedPage(p *page) { s.navigation = s.navigation.WithoutPage(p) }

func (s *session) inheritVisits(old *session) { s.navigation = old.navigation }
