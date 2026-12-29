package app

// Cross-feature coordination. Resolve a saved recent target into a page read through its
// registered behavior.

import (
	"context"
	"fmt"
	"xggit/internal/feature/pages"
	"xggit/internal/preferences"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/search"
	"xggit/internal/feature/tag"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
	"xggit/internal/refname"
)

func recentTypedRebuildReason(v navVisit) string {
	return v.RebuildReason(behaviorOf(v.PageKind).revive)
}

func (a *App) rebuildRecentTypedPage(e *cmdexec.Execution, s *session, v navVisit) {
	v, originalID := v.CaptureRebuild()
	a.supersedeNavigation(s)
	origin, r := s.current(), s.repo
	historyPolicy := preferences.HistoryReadPolicy(a.prefs.HistoryBatch, a.prefs.AutoHistoryLimit)
	a.taskRepo(&s.recentJob, r, "open-recent-"+string(v.PageKind), func(ctx context.Context) (func(), error) {
		fresh, err := v.OpenRepository(ctx, r.Location())
		if err != nil {
			return nil, err
		}
		reopen := behaviorOf(v.PageKind).reopen
		if reopen == nil {
			return nil, fmt.Errorf("此类最近页面暂不支持重建")
		}
		initialize, err := reopen(a, ctx, fresh, v.PageTarget, historyPolicy)
		if err != nil {
			return nil, err
		}
		resolved, err := v.ResolvedTarget()
		if err != nil {
			return nil, err
		}
		return func() {
			if _, err := a.recentPageVisit(s, originalID); err != nil || !a.readingStillCurrent(lifecycleOf(e)) {
				s.recentJob.SetOutcome("canceled", s.recentJob.Completed, s.recentJob.Err)
				return
			}
			if p := recentPageMatch(s, resolved); p != nil {
				a.activateRecentReader(e, p, resolved)
				return
			}
			p := newPage(fresh, "", resolved.PageKind)
			initialize(p)
			setup := resolved.PageSetup(p.Kind(), p.timeline.Len(), p.search.Count())
			if setup.Title != "" {
				p.installPageState(p.WithTitle(setup.Title))
			}
			if !p.matchesReading(resolved.ReadingKey()) {
				s.recentJob.SetOutcome("failed", s.recentJob.Completed, a.tr("页面目标已变化，请重新选择"))
				return
			}
			if setup.Revision {
				p.installTimeline(p.timeline.StartRecent(currentFilter(s, p)))
				if setup.Detail {
					a.applySelectedCommitState(p, p.timeline.Commit(0))
				}
			}
			opening, err := a.preparePageOpen(s, origin, pageOpenPlan{destination: p, create: true, activate: true})
			if err != nil {
				if e.Kernel.Result.Error == nil {
					e.Fail("invalid_target", err.Error())
				}
				return
			}
			before := a.lifecycleValue(s, origin, origin.repo, "reading")
			after := a.lifecycleValue(s, p, p.repo, "rebuilt")
			if !a.publishReadLifecycle(e, "page.rebuilt", before, after, opening.install) {
				return
			}
			if setup.Detail {
				a.readCommandDetail(e, p)
			}
			if setup.SearchContext {
				a.searchContext(p)
			}
		}, nil
	})
}

func (*App) reopenRevision(ctx context.Context, r *gitread.Repo, t *navPageTarget, policy recentHistoryPolicy) (func(*page), error) {
	return readRecentHistoryPage(ctx, r, *t.Query, policy)
}

func (*App) reopenTag(ctx context.Context, r *gitread.Repo, t *navPageTarget, _ recentHistoryPolicy) (func(*page), error) {
	// The name is a display label. The saved object remains the target even
	// when that reference has moved or disappeared since the page closed.
	target := tag.Target{Name: t.Name, Object: t.Revision}
	content, err := tag.Read(ctx, r, target)
	if err != nil {
		return nil, err
	}
	return func(p *page) {
		p.installPageState(p.WithTitle("Tag · " + refname.Label(t.Name)))
		p.showRecentTag(target, content)
	}, nil
}

func (*App) reopenSearch(ctx context.Context, r *gitread.Repo, t *navPageTarget, _ recentHistoryPolicy) (func(*page), error) {
	// Also verify empty queries: Grep intentionally skips Git for empty text.
	if _, err := r.Resolve(ctx, t.Revision); err != nil {
		return nil, err
	}
	results, err := search.Read(ctx, r, t.Revision, search.Query{Text: t.Text, Regexp: t.Regexp}, t.Subset)
	if err != nil {
		return nil, err
	}
	return func(p *page) {
		p.installPageState(p.WithRevision(t.Revision))
		p.installTimeline(p.timeline.WithDraft(p.timeline.Draft().WithText(t.Text).WithRegexp(t.Regexp)))
		p.fillResults(t.Subset, results)
	}, nil
}

func (a *App) reopenComparison(ctx context.Context, r *gitread.Repo, t *navPageTarget, _ recentHistoryPolicy) (func(*page), error) {
	load := pages.Load{ReadingTarget: readtarget.ForFile(*t.Comparison, t.Scope, t.Path, t.Side)}
	if err := load.Prepare(ctx, readingSources(a.fileReader()), r, pages.LoadPolicy{}); err != nil {
		return nil, err
	}
	if err := t.ResolvePath(load.SinglePath); err != nil {
		return nil, err
	}
	return func(p *page) {
		p.installPageState(p.WithTitle(load.ReopenedTitle(a.short)))
		p.installReadingLoad(load)
		if load.Content != nil {
			a.installFileContent(p, load.Content)
		} else if notice := load.EmptyChangeNotice(); notice != "" {
			p.installDetailState(p.info.WithNotice(notice))
		}
		rememberDetail(p)
	}, nil
}
