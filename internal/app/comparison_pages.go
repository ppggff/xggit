package app

// Cross-feature coordination. Coordinate comparison visits, configuration changes and the
// resulting detail reads.

import (
	"context"
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/compare"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// comparisonHost serves the commands of the page they name.
type comparisonHost struct{ pageHost }

func (t availabilityContext) comparisonHost() comparisonHost { return comparisonHost{t.pageHost()} }

// comparison is the page with what it compares, as far as drawing needs it.
func (p *page) comparison() compare.Page {
	v := compare.Page{
		Fixed: p.Kind() == pagekind.Compare, Lists: hasHistory(p), Pair: p.timeline.Selected().Len() == 2,
		Commit: p.Commit(), Path: p.CurrentPath(), OldPath: p.File().OldPath, State: p.compare,
	}
	if p.repo != nil {
		v.Target, v.EmptyTree = p.Comparison(), p.repo.EmptyTree
	}
	return v
}

// comparisonReading adds how far the page has been read.
func (p *page) comparisonReading() compare.Page {
	v := p.comparison()
	v.Restoring, v.Pending, v.Failed = p.restoreUnfinished(), detailTargetPending(p), p.detailJob.Err != ""
	if !p.detail.Next().Selected && detailFileBelongsToSelection(p) {
		v.Kept = p.CurrentPath()
	}
	v.Reading, v.Configured, v.Parts = p.ReadingTarget(), readingConfiguration(p), p.info.Parts()
	v.Working, v.Stash, v.Described = p.Kind() == pagekind.Working, p.Kind() == pagekind.Stash, p.info.Info()
	v.Blocked = readingPageDisabled(p, "comparison.configure")
	return v
}

func comparisonOptions(p *page) *compare.Options {
	if !readingPage(p) {
		return nil
	}
	return p.comparisonReading().Options()
}

func readingConfiguration(p *page) feature.ConfigurationSummary {
	return feature.ConfigurationSummary{Comparison: p.Comparison(), Scope: p.Scope(), Part: p.info.Part(), Parent: p.info.Parent() + 1, Order: p.timeline.Criteria().Order}
}

func (h comparisonHost) Page() compare.Page {
	if h.owner == nil || h.page == nil {
		return compare.Page{}
	}
	v := h.page.comparisonReading()
	v.Covered, v.Window = h.a.workspaceModalOpen(), h.a.win != nil || h.a.uiPost != nil
	v.Closed = h.owner.unavailable.Present()
	return v
}

func (h comparisonHost) Front(repository, id string) error {
	s, p := h.owner, h.page
	if repository != "" || id != "" {
		var err error
		if s, p, err = h.a.commandOwnerPage(cmdexec.Address{Repository: repository, Page: id}, func(p *page) bool { return p != nil }); err != nil {
			return err
		}
	}
	switch {
	case s == nil || p == nil:
		return fmt.Errorf("当前页面不支持此阅读操作")
	case s.unavailable.Present():
		return fmt.Errorf("仓库暂不可用，请重试")
	case p != h.page || !h.a.foregroundPage(s, p):
		return fmt.Errorf("比较需要在当前页面查看")
	}
	return nil
}

func (h comparisonHost) Listed(oid string) gitread.Commit { return h.page.comparisonListCommit(oid) }

func (h comparisonHost) Settle(leaving bool) error {
	h.page.captureBodyComponentPose()
	if leaving {
		return h.a.handoffCollaborationInput(h.owner, h.page)
	}
	return nil
}

func (h comparisonHost) Lifecycle(phase string) feature.LifecycleSummary {
	return h.a.lifecycleValue(h.owner, h.page, h.page.repo, phase)
}

func (h comparisonHost) Publish(e *cmdexec.Execution, kind string, before, after cmdkernel.Facts, apply func(compare.Display)) bool {
	return h.a.publishReadModel(e, kind, cmdkernel.Target{Facts: before}, cmdkernel.Target{Facts: after}, func() { apply(h) })
}

func (h comparisonHost) ReadDetails(e *cmdexec.Execution) { h.a.readCommandDetail(e, h.page) }

// A commit of a comparison takes over the details. What the page showed before
// is also what the workspace file goes on to keep of it.
func (h comparisonHost) ShowCommit(commit gitread.Commit, visit compare.Visit) {
	p := h.page
	if !p.compare.Visiting() {
		saved := capturePage(p)
		p.compared = &saved
	}
	p.showDetails(func() detailTarget {
		h.a.applySelectedCommitState(p, commit)
		p.installTimeline(p.timeline.Selecting([]string{commit.OID}))
		p.compare = p.compare.WithVisit(visit)
		p.unlimitTarget()
		return detailTarget{Selected: true}
	})
}

func (h comparisonHost) ShowCompared() {
	p := h.page
	saved := p.compared
	visit, visiting := p.compare.Visit()
	if !visiting {
		return
	}
	p.showDetails(func() detailTarget {
		p.endVisit()
		p.compare = p.compare.WithEnds(visit.Ends)
		p.installTimeline(p.timeline.Selecting(saved.Selected))
		p.installTarget(visit.Target)
		p.installPageState(p.WithCommit(visit.Commit).WithMode(saved.Mode))
		p.installDetailState(p.info.WithParent(saved.Parent))
		p.installDetailState(p.info.WithInfo(saved.InfoOpen))
		p.installBodyState(p.fileBody.WithContext(saved.DiffContext, saved.FullContext))
		p.installFilesState(p.files.Viewed(readPageFilesFields(saved), saved.Comparison))
		next := detailTarget{Selected: true, Path: visit.Path}
		if next.Path != "" {
			next.Reading = saved
		}
		return next
	})
}

// endVisit forgets the commit of a comparison that was looked at, and what the
// page showed before it.
func (p *page) endVisit() { p.compare, p.compared = p.compare.WithoutVisit(), nil }

// showDetails starts the details with a fresh view, which change may fill.
func (p *page) showDetails(change func() detailTarget) {
	p.installDetailState(p.info.WithHidden(false))
	p.installFilesState(p.files.Fresh())
	p.installPendingDetail(p.detail.Park(change()))
}

func (h comparisonHost) ShowConfigured(next feature.ConfigurationSummary, swapped bool) {
	p := h.page
	if swapped && p.comparison().Explicit() || p.Kind() == pagekind.Working && p.Scope() != next.Scope {
		p.installPendingDetail(p.detail.ExpectSelection(true))
	}
	p.configureReading(next, swapped)
	p.installDetailState(p.info.WithPart(next.Part).WithParent(next.Parent - 1))
	p.installPendingDetail(p.detail.Park(detailTarget{Selected: p.detail.Next().Selected, Path: p.CurrentPath()}))
}

func (p *page) installComparisonEnds(pair [2]gitread.Commit) {
	if pair[0].OID == "" && pair[1].OID == "" {
		return
	}
	p.compare = p.compare.WithEnds(pair)
	if p.Kind() == pagekind.Compare && !p.compare.Visiting() && pair[1].OID != "" && pair[1].OID == p.Comparison().New {
		p.installPageState(p.WithCommit(pair[1]))
	}
}

// comparisonCommit finds a commit of the comparison, listed or not.
func (p *page) comparisonCommit(oid string) gitread.Commit {
	if oid != "" {
		if _, pair, paired := p.comparison().Compared(); paired {
			for _, commit := range pair {
				if commit.OID == oid {
					return commit
				}
			}
		}
	}
	return p.comparisonListCommit(oid)
}

func (p *page) comparisonListCommit(oid string) gitread.Commit {
	if oid == "" || !p.hasComparisonTable() {
		return gitread.Commit{}
	}
	return p.displayedHistory().layout.Find(oid)
}

func (p *page) hasComparisonTable() bool { return p.comparison().Table() }

// comparisonRead is the read of the commits between the two that are compared.
// It follows from what the page in front shows, and no command asks for it.
type comparisonRead struct {
	page  *page
	query compare.Query
	job   cmdexec.Slot
}

func (a *App) wantedComparisonHistory(p *page) (compare.Query, bool) {
	if p == nil {
		return compare.Query{}, false
	}
	return p.comparisonReading().Wanted(func() string {
		executor, err := a.configuredExecutionForLocation(p.repo.Location())
		return cmdkernel.Key([]any{p.repo.Location(), executor, fmt.Sprint(err)})
	})
}

func (a *App) maintainComparisonHistoryRead() {
	active := &a.comparisonHistoryRead
	owner := a.current()
	var p *page
	if owner != nil && !a.closing {
		p = owner.current()
	}
	query, wanted := a.wantedComparisonHistory(p)
	if !wanted {
		p = nil
	}
	if active.page != p || active.query != query {
		active.job.Stop()
		active.page, active.query = p, query
	}
	if p == nil || active.job.Busy || p.compare.Timeline().Answers(query) || a.win == nil && a.uiPost == nil {
		return
	}
	repo := p.repo
	focus := a.navigationFocus()
	resources := a.snapshotReadResources(repo.Location())
	refused := resources.err
	resources.err = nil
	a.runTask(nil, nil, &active.job, repo.Location(), "comparison-history", resources, cmdkernel.DiscardCanceledRead, func(ctx context.Context) (func(), error) {
		result, err := query.Read(ctx, repo, refused)
		return func() {
			if a.closing || a.navigationFocus() != focus || !a.foregroundPage(owner, p) || p.repo != repo {
				return
			}
			if now, wanted := a.wantedComparisonHistory(p); wanted && now == query {
				p.compare = p.compare.WithTimeline(result)
			}
		}, err
	})
}

func (p *page) installComparisonState(next compare.State) { p.compare = next }

func (p *page) copyDisplayedComparison(snapshot *page) {
	snapshot.compare = p.compare.OfDetails()
	snapshot.compared = p.compared
}

func (a *App) stopComparisonHistory() { a.comparisonHistoryRead.job.Stop() }
