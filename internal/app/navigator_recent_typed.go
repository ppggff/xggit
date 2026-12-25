package app

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/tag"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
	"xggit/internal/refname"
	"xggit/internal/searchread"
)

func safeRecentPath(p string) bool {
	return p != "" && p != "." && !path.IsAbs(p) && path.Clean(p) == p && p != ".." && !strings.HasPrefix(p, "../") && !strings.ContainsRune(p, 0)
}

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
	key, _ := pageTargetKey(target)
	if target == nil || key != v.Target {
		return "最近页面目标无效"
	}
	return ""
}

func reviveRevision(t *navPageTarget) (*navPageTarget, string) {
	if !validRecentHistoryQuery(t.Query) {
		return nil, "最近页面的版本或路径无效"
	}
	return buildPageTarget(&page{pageQueryState: pageQueryState{query: *t.Query}, pageState: pageState{kind: pagekind.Revision}}), ""
}
func reviveTag(t *navPageTarget) (*navPageTarget, string) {
	if !historyread.FixedRevision(t.Revision) || t.Name == "" || strings.ContainsRune(t.Name, 0) {
		return nil, "最近页面的版本或路径无效"
	}
	p := &page{pageState: pageState{kind: pagekind.Tag}}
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
	if !historyread.FixedRevision(c.New) || c.Old != "" && !historyread.FixedRevision(c.Old) || c.Old == "" && !safeRecentPath(t.Path) {
		return nil, "最近页面的版本或路径无效"
	}
	if t.Path != "" && !safeRecentPath(t.Path) || t.Side < 0 || t.Side > 1 || t.Side != 0 && t.Path == "" {
		return nil, "最近页面的版本或路径无效"
	}
	return targetNavigation(readtarget.ReadingTarget{Comparison: c, SinglePath: t.Path, Side: t.Side}), ""
}
func reviveSearch(t *navPageTarget) (*navPageTarget, string) {
	if t.Revision == "WORKTREE" || t.Revision == "INDEX" {
		return nil, "工作区目标暂不支持从最近记录重建"
	}
	if !historyread.FixedRevision(t.Revision) {
		return nil, "最近页面的版本或路径无效"
	}
	for _, k := range t.Subset {
		if !safeRecentPath(k.Path) || k.Line < 1 {
			return nil, "最近页面目标无效"
		}
	}
	return buildPageTarget(&page{pageState: pageState{kind: pagekind.Search, sourceRev: t.Revision}, searchSubset: t.Subset,
		searchReading: searchReading{index: map[string]map[int]gitread.Match{}, text: t.Text, regexp: t.Regexp}}), ""
}

func (a *App) rebuildRecentTypedPage(e *cmdexec.Execution, s *session, v navVisit) {
	// Capture immutable target metadata before scheduling, independently of prefs.
	v.PageTarget = clonePageTarget(v.PageTarget)
	originalID := recentPageID(v)
	cancelResultOpen(s)
	a.openJob.Stop()
	s.locateJob.Stop()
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
			v.Target, _ = pageTargetKey(v.PageTarget)
			if validVisitTarget(v) != "" {
				return nil, fmt.Errorf("最近页面目标无效")
			}
		}
		return func() {
			if _, err := a.recentPageVisit(s, originalID); err != nil || !a.readingStillCurrent(lifecycleOf(e)) {
				s.recentJob.Result = "canceled"
				return
			}
			if p := recentPageMatch(s, v); p != nil {
				a.activateRecentReader(e, p, v)
				return
			}
			p := newPage(fresh, "", v.PageKind)
			initialize(p)
			if p.kind == pagekind.Revision && v.Label != "" {
				p.pageState = p.withTitle(v.Label)
			}
			// Reject any reader/default that cannot preserve the captured semantic target.
			if !v.readingKey().matches(p) {
				s.recentJob.Result = "failed"
				s.recentJob.Err = a.tr("页面目标已变化，请重新选择")
				return
			}
			// Prepare the initial selection on the private candidate. Rebuilding
			// publishes the complete page, rather than changing its target later.
			if p.kind == pagekind.Revision {
				applied := installedFilterState(p.query, currentFilter(s, p))
				p.appliedFilter = &applied
				if len(p.commits) > 0 {
					p.row = 0
					p.selected.Add(p.commits[0].OID)
					a.applySelectedCommitState(p, p.commits[0])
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
			if p.kind == pagekind.Revision {
				if len(p.commits) > 0 {
					a.readCommandDetail(e, p)
				}
			}
			if p.kind == pagekind.Search && len(p.matches) > 0 {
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
		p.pageState = p.withTitle("Tag · " + refname.Label(t.Name))
		p.showTag(target)
		p.tagContent = content
	}, nil
}

func (*App) reopenSearch(ctx context.Context, r *gitread.Repo, t *navPageTarget, _ recentHistoryPolicy) (func(*page), error) {
	// Also verify empty queries: Grep intentionally skips Git for empty text.
	if _, err := r.Resolve(ctx, t.Revision); err != nil {
		return nil, err
	}
	result, err := searchread.Read(ctx, r, searchread.Query{Revision: t.Revision, Text: t.Text, Regexp: t.Regexp, Subset: t.Subset})
	if err != nil {
		return nil, err
	}
	return func(p *page) {
		p.pageState, p.draft = p.withRevision(t.Revision), p.draft.WithText(t.Text).WithRegexp(t.Regexp)
		p.searchSubset = slices.Clone(t.Subset)
		p.resetSearchResults(result.Hits, result.Index, t.Text, t.Regexp)
		if len(result.Hits) > 0 {
			p.matchRow = 0
			p.matchSelected.Add(0)
		}
	}, nil
}

func (a *App) reopenComparison(ctx context.Context, r *gitread.Repo, t *navPageTarget, _ recentHistoryPolicy) (func(*page), error) {
	load := readingLoad{ReadingTarget: readtarget.ReadingTarget{Comparison: *t.Comparison, SinglePath: t.Path, Scope: t.Scope, Side: t.Side}}
	if err := load.prepare(ctx, a.fileReader(), r, readingPolicy{}); err != nil {
		return nil, err
	}
	if load.SinglePath != t.Path {
		if !safeRecentPath(load.SinglePath) {
			return nil, fmt.Errorf("页面目标已变化，请重新选择")
		}
		t.Path = load.SinglePath
	}
	return func(p *page) {
		title := "比较 · " + a.short(load.Comparison.Old) + " → " + a.short(load.Comparison.New)
		if load.SinglePath != "" {
			title = path.Base(load.SinglePath)
			if load.mode == 1 {
				title = "文件 · " + title
			}
		}
		p.pageState = p.withTitle(title)
		load.install(p)
		if load.content != nil {
			a.installFileContent(p, load.content)
		} else if len(load.files) == 0 {
			p.message = "此范围没有文件改动"
		}
		rememberDetail(p)
	}, nil
}
