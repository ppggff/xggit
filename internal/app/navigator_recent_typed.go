package app

// Cross-feature coordination. Resolve a saved recent target into a page read through its
// registered behavior.

import (
	"context"
	"fmt"
	"path"
	"strings"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/feature/search"
	"xggit/internal/feature/tag"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
	"xggit/internal/refname"
	"xggit/internal/searchread"
)

// Pure validation: querying availability never probes Git or migrates records.
// Live exact matches remain usable even when a closed target cannot be rebuilt.
func recentTypedRebuildReason(v navVisit) string {
	revive := behaviorOf(v.PageKind).revive
	if revive == nil {
		return "此类最近页面暂不支持重建"
	}
	if v.PageTarget == nil {
		return "最近页面仅保存了目标摘要，无法重建"
	}
	target, reason := revive(v.PageTarget)
	if reason != "" {
		return reason
	}
	key, _ := navigator.TargetKey(target)
	if target == nil || key != v.Target {
		return "最近页面目标无效"
	}
	return ""
}

func reviveRevision(t *navPageTarget) (*navPageTarget, string) {
	if !navigator.ValidHistoryQuery(t.Query) {
		return nil, "最近页面的版本或路径无效"
	}
	p := pageProjection(nil, pages.State{}.WithKind(pagekind.Revision))
	p.installTimeline(history.State{}.WithQuery(*t.Query))
	return buildPageTarget(p), ""
}
func reviveTag(t *navPageTarget) (*navPageTarget, string) {
	if !historyread.FixedRevision(t.Revision) || t.Name == "" || strings.ContainsRune(t.Name, 0) {
		return nil, "最近页面的版本或路径无效"
	}
	p := pageProjection(nil, pages.State{}.WithKind(pagekind.Tag))
	p.showTag(tag.Target{Name: t.Name, Object: t.Revision})
	return buildPageTarget(p), ""
}
func reviveComparison(t *navPageTarget) (*navPageTarget, string) {
	if t.Comparison == nil {
		return nil, "最近页面目标无效"
	}
	c := *t.Comparison
	if c.Scope != "" || t.Scope != "" || c.New == "WORKTREE" || c.New == "INDEX" {
		return nil, "工作区目标暂不支持从最近记录重建"
	}
	if !historyread.FixedRevision(c.New) || c.Old != "" && !historyread.FixedRevision(c.Old) || c.Old == "" && !navigator.SafePath(t.Path) {
		return nil, "最近页面的版本或路径无效"
	}
	if t.Path != "" && !navigator.SafePath(t.Path) || t.Side < 0 || t.Side > 1 || t.Side != 0 && t.Path == "" {
		return nil, "最近页面的版本或路径无效"
	}
	return navigator.ComparisonTarget(readtarget.ForFile(c, "", t.Path, t.Side)), ""
}
func reviveSearch(t *navPageTarget) (*navPageTarget, string) {
	if t.Revision == "WORKTREE" || t.Revision == "INDEX" {
		return nil, "工作区目标暂不支持从最近记录重建"
	}
	if !historyread.FixedRevision(t.Revision) {
		return nil, "最近页面的版本或路径无效"
	}
	for _, k := range t.Subset {
		if !navigator.SafePath(k.Path) || k.Line < 1 {
			return nil, "最近页面目标无效"
		}
	}
	p := pageProjection(nil, pages.State{}.WithKind(pagekind.Search).WithRevision(t.Revision))
	p.fillResults(t.Subset, search.ResultsOf(search.Query{Text: t.Text, Regexp: t.Regexp}, searchread.Result{}))
	return buildPageTarget(p), ""
}

func (a *App) rebuildRecentTypedPage(e *cmdexec.Execution, s *session, v navVisit) {
	// Capture immutable target metadata before scheduling, independently of prefs.
	v.PageTarget = navigator.CloneTarget(v.PageTarget)
	originalID := navigator.RecordID(v)
	cancelResultOpen(s)
	a.stopRepositoryOpen()
	s.stopLocateRead()
	s.workJob.Stop()
	origin, r := s.current(), s.repo
	historyPolicy := a.recentHistoryPolicy()
	a.taskRepo(&s.recentJob, r, "open-recent-"+string(v.PageKind), func(ctx context.Context) (func(), error) {
		fresh, err := gitread.Open(ctx, r.Location())
		if err != nil {
			return nil, err
		}
		if fresh.Identity() != v.Common {
			return nil, fmt.Errorf("仓库身份已变化，原页面保持")
		}
		reopen := behaviorOf(v.PageKind).reopen
		if reopen == nil {
			return nil, fmt.Errorf("此类最近页面暂不支持重建")
		}
		initialize, err := reopen(a, ctx, fresh, v.PageTarget, historyPolicy)
		if err != nil {
			return nil, err
		}
		// A verified rename can update only the private copy's path.
		// Revalidate the original visit before publishing the resolved target.
		if v.PageTarget.Path != v.Path {
			v.Path = v.PageTarget.Path
			v.Target, _ = navigator.TargetKey(v.PageTarget)
			if navigator.InvalidTarget(v) != "" {
				return nil, fmt.Errorf("最近页面目标无效")
			}
		}
		return func() {
			if _, err := a.recentPageVisit(s, originalID); err != nil || !a.readingStillCurrent(lifecycleOf(e)) {
				s.recentJob.SetOutcome("canceled", s.recentJob.Completed, s.recentJob.Err)
				return
			}
			if p := recentPageMatch(s, v); p != nil {
				a.activateRecentReader(e, p, v)
				return
			}
			p := newPage(fresh, "", v.PageKind)
			initialize(p)
			if p.Kind() == pagekind.Revision && v.Label != "" {
				p.installPageState(p.WithTitle(v.Label))
			}
			// Reject any reader/default that cannot preserve the captured semantic target.
			if !p.matchesReading(v.ReadingKey()) {
				s.recentJob.SetOutcome("failed", s.recentJob.Completed, a.tr("页面目标已变化，请重新选择"))
				return
			}
			// Prepare the initial selection on the private candidate. Rebuilding
			// publishes the complete page, rather than changing its target later.
			if p.Kind() == pagekind.Revision {
				applied := installedFilterState(p.timeline.Query(), currentFilter(s, p))
				p.installTimeline(p.timeline.WithAppliedFilter(&applied))
				if p.timeline.Len() > 0 {
					p.installTimeline(p.timeline.WithRow(0))
					p.installTimeline(p.timeline.Adding(p.timeline.ID(0)))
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
			if p.Kind() == pagekind.Revision {
				if p.timeline.Len() > 0 {
					a.readCommandDetail(e, p)
				}
			}
			if p.Kind() == pagekind.Search && p.search.Count() > 0 {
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
	if load.SinglePath != t.Path {
		if !navigator.SafePath(load.SinglePath) {
			return nil, fmt.Errorf("页面目标已变化，请重新选择")
		}
		t.Path = load.SinglePath
	}
	return func(p *page) {
		title := "比较 · " + a.short(load.Comparison.Old) + " → " + a.short(load.Comparison.New)
		if load.SinglePath != "" {
			title = path.Base(load.SinglePath)
			if load.Mode == 1 {
				title = "文件 · " + title
			}
		}
		p.installPageState(p.WithTitle(title))
		p.installReadingLoad(load)
		if load.Content != nil {
			a.installFileContent(p, load.Content)
		} else if len(load.Files) == 0 {
			p.installDetailState(p.info.WithNotice("此范围没有文件改动"))
		}
		rememberDetail(p)
	}, nil
}
