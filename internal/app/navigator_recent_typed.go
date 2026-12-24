package app

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/searchread"
)

func safeRecentPath(p string) bool {
	return p != "" && p != "." && !path.IsAbs(p) && path.Clean(p) == p && p != ".." && !strings.HasPrefix(p, "../") && !strings.ContainsRune(p, 0)
}

// Pure validation: querying availability never probes Git or migrates records.
// Live exact matches remain usable even when a closed target cannot be rebuilt.
func recentTypedRebuildReason(v navVisit) string {
	if v.PageKind != "compare" && v.PageKind != "search" && v.PageKind != "tag" && v.PageKind != "revision" {
		return "此类最近页面暂不支持重建"
	}
	t := v.PageTarget
	if t == nil {
		return "最近页面仅保存了目标摘要，无法重建"
	}
	var target *navPageTarget
	switch v.PageKind {
	case "revision":
		if !validRecentHistoryQuery(t.Query) {
			return "最近页面的版本或路径无效"
		}
		target = buildPageTarget(&page{pageQueryState: pageQueryState{query: *t.Query}, kind: "revision"})
	case "tag":
		if !fixedFileRevision(t.Revision) || t.Name == "" || strings.ContainsRune(t.Name, 0) {
			return "最近页面的版本或路径无效"
		}
		target = buildPageTarget(&page{pageQueryState: pageQueryState{draft: historyread.NewDraft().WithText(t.Name)}, kind: "tag", readingSession: readingSession{sourceRev: t.Revision}})
	case "compare":
		if t.Comparison == nil {
			return "最近页面目标无效"
		}
		c := *t.Comparison
		if c.Scope != "" || t.Scope != "" || c.New == "WORKTREE" || c.New == "INDEX" {
			return "工作区目标暂不支持从最近记录重建"
		}
		if !fixedFileRevision(c.New) || c.Old != "" && !fixedFileRevision(c.Old) || c.Old == "" && !safeRecentPath(t.Path) {
			return "最近页面的版本或路径无效"
		}
		if t.Path != "" && !safeRecentPath(t.Path) || t.Side < 0 || t.Side > 1 || t.Side != 0 && t.Path == "" {
			return "最近页面的版本或路径无效"
		}
		target = (readingTarget{comparison: c, singlePath: t.Path, side: t.Side}).navigation()
	case "search":
		if t.Revision == "WORKTREE" || t.Revision == "INDEX" {
			return "工作区目标暂不支持从最近记录重建"
		}
		if !fixedFileRevision(t.Revision) {
			return "最近页面的版本或路径无效"
		}
		for _, k := range t.Subset {
			if !safeRecentPath(k.Path) || k.Line < 1 {
				return "最近页面目标无效"
			}
		}
		target = buildPageTarget(&page{kind: "search", readingSession: readingSession{sourceRev: t.Revision}, searchSubset: t.Subset,
			searchReading: searchReading{index: map[string]map[int]gitread.Match{}, text: t.Text, regexp: t.Regexp}})
	}
	key, _ := pageTargetKey(target)
	if target == nil || key != v.Target {
		return "最近页面目标无效"
	}
	return ""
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
	a.taskRepo(&s.recentJob, r, "open-recent-"+v.PageKind, func(ctx context.Context) (func(), error) {
		fresh, err := gitread.Open(ctx, r.Location())
		if err != nil {
			return nil, err
		}
		if fresh.Identity() != v.Common {
			return nil, fmt.Errorf("仓库身份已变化，原页面保持")
		}
		initialize, err := a.readRecentTypedPage(ctx, fresh, v.PageTarget, historyPolicy)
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
			if p.kind == "revision" && v.Label != "" {
				p.title = v.Label
			}
			// Reject any reader/default that cannot preserve the captured semantic target.
			if !v.readingKey().matches(p) {
				s.recentJob.Result = "failed"
				s.recentJob.Err = a.tr("页面目标已变化，请重新选择")
				return
			}
			// Prepare the initial selection on the private candidate. Rebuilding
			// publishes the complete page, rather than changing its target later.
			if p.kind == "revision" {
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
			if p.kind == "revision" {
				if len(p.commits) > 0 {
					a.readCommandDetail(e, p)
				}
			}
			if p.kind == "search" && len(p.matches) > 0 {
				a.searchContext(p)
			}
		}, nil
	})
}

func (a *App) readRecentTypedPage(ctx context.Context, r *gitread.Repo, t *navPageTarget, historyPolicy recentHistoryPolicy) (func(*page), error) {
	if t.Kind == "revision" {
		return readRecentHistoryPage(ctx, r, *t.Query, historyPolicy)
	}
	if t.Kind == "tag" {
		// The name is a display label. The saved object remains the target even
		// when that reference has moved or disappeared since the page closed.
		info, err := r.TagInfo(ctx, t.Revision)
		if err != nil {
			return nil, err
		}
		info.Name = t.Name
		return func(p *page) {
			p.title = "Tag · " + refLabel(t.Name)
			p.sourceRev, p.draft, p.tag = t.Revision, p.draft.WithText(t.Name), &info
		}, nil
	}
	if t.Kind == "search" {
		// Also verify empty queries: Grep intentionally skips Git for empty text.
		if _, err := r.Resolve(ctx, t.Revision); err != nil {
			return nil, err
		}
		result, err := searchread.Read(ctx, r, searchread.Query{Revision: t.Revision, Text: t.Text, Regexp: t.Regexp, Subset: t.Subset})
		if err != nil {
			return nil, err
		}
		return func(p *page) {
			p.sourceRev, p.draft = t.Revision, p.draft.WithText(t.Text).WithRegexp(t.Regexp)
			p.searchSubset = slices.Clone(t.Subset)
			p.resetSearchResults(result.Hits, result.Index, t.Text, t.Regexp)
			if len(result.Hits) > 0 {
				p.matchRow = 0
				p.matchSelected.Add(0)
			}
		}, nil
	}
	load := readingLoad{readingTarget: readingTarget{comparison: *t.Comparison, singlePath: t.Path, scope: t.Scope, side: t.Side}}
	if err := load.prepare(ctx, a.fileReader(), r, readingPolicy{}); err != nil {
		return nil, err
	}
	if load.singlePath != t.Path {
		if !safeRecentPath(load.singlePath) {
			return nil, fmt.Errorf("页面目标已变化，请重新选择")
		}
		t.Path = load.singlePath
	}
	return func(p *page) {
		p.title = "比较 · " + a.short(load.comparison.Old) + " → " + a.short(load.comparison.New)
		if load.singlePath != "" {
			p.title = path.Base(load.singlePath)
			if load.mode == 1 {
				p.title = "文件 · " + p.title
			}
		}
		load.install(p)
		if load.content != nil {
			load.content.install(a, p)
		} else if len(load.files) == 0 {
			p.message = "此范围没有文件改动"
		}
		rememberDetail(p)
	}, nil
}
