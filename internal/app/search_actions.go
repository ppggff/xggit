package app

import (
	"fmt"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
)

// Availability asks only whether a loaded result exists; it must not build a
// copy of every selected commit or match while describing the command catalog.
func hasSelectedMatch(p *page) bool {
	if p.matchSelected.Len() == 0 {
		return false
	}
	for i := range p.matches {
		if p.matchSelected.Has(i) {
			return true
		}
	}
	return false
}
func hasSelectedHistory(p *page) bool {
	if p.selected.Len() == 0 {
		return false
	}
	for _, co := range p.commits {
		if p.selected.Has(co.OID) {
			return true
		}
	}
	return false
}

func selectedMatches(p *page) []gitread.Match {
	var out []gitread.Match
	for i, m := range p.matches {
		if p.matchSelected.Has(i) {
			out = append(out, m)
		}
	}

	return out
}
func selectedHistory(p *page) []gitread.Commit {
	if small, ok := smallHistorySelection(p, &p.selected.Selection); ok {
		return small
	}
	var out []gitread.Commit
	// Use the loaded traversal, not folded rows; a folded selected commit remains selected.
	for _, co := range p.commits {
		if p.selected.Has(co.OID) {
			out = append(out, co)
		}
	}
	return out
}
func (a *App) selectedSearchTab(s *session, p *page) {

	hits := selectedMatches(p)
	if len(hits) == 0 {
		return
	}
	q := newPage(p.repo, "", pagekind.Search)
	q.pageState = q.withRevision(p.sourceRev)
	q.draft = q.draft.WithText(p.searchReading.text).WithRegexp(p.searchReading.regexp)
	for i, m := range hits {
		hits[i].Ranges = slices.Clone(m.Ranges)
		q.searchSubset = append(q.searchSubset, searchread.Target{Path: m.Path, Line: m.Line})
	}
	q.resetSearchResults(hits, searchread.Index(hits), p.searchReading.text, p.searchReading.regexp)
	q.matchRow = 0
	q.matchSelected.Add(0)
	if !a.addPage(s, q) {
		return
	}
	a.searchContext(q)
}
func (a *App) selectedHistoryTab(s *session, p *page) {

	chosen := selectedHistory(p)
	if len(chosen) == 0 {
		return
	}
	q := newPage(p.repo, fmt.Sprintf("结果选集 · %d", len(chosen)), pagekind.Revision)
	q.recordHistoryVisit = true
	for _, co := range chosen {
		q.query.Exact = append(q.query.Exact, co.OID)
	}
	q.query.Tips = slices.Clone(q.query.Exact)
	q.query.Order = p.query.Order
	if !a.addPage(s, q) {
		return
	}
	a.history(s, q, false)
}
func (a *App) stepHistory(e *cmdexec.Execution, s *session, p *page, delta int) error {
	if e == nil || e.Kernel == nil || lifecycleOf(e) == nil || lifecycleOf(e).route != "search.navigate" || lifecycleOf(e).owner != s || lifecycleOf(e).origin != p || a.commands.active != e || !a.taskOwnerAllowed(e, a.commands.activeTask) || !lifecycleOf(e).originGuard.Matches(a.liveOpenPageGuard(s, p)) {
		return fmt.Errorf("历史导航缺少原执行目标")
	}
	if len(p.graph.Rows) == 0 {
		return fmt.Errorf("当前页面没有搜索结果")
	}
	row := p.row + delta
	if row >= len(p.graph.Rows) && delta > 0 && p.more {
		p.searchAdvance = true
		a.history(s, p, true)
		return nil
	}
	if p.row < 0 {
		row = 0
	}
	row = max(0, min(len(p.graph.Rows)-1, row))
	intent, err := a.resolveHistorySelection(cmdexec.Args{Repository: a.repositoryCommandKey(s), Page: p.id, Mode: "replace", Commits: []string{p.graph.Rows[row].Commit.OID}})
	if err != nil {
		return err
	}
	// Reuse is limited to an identical root command. This navigation owns its
	// own read, including when it continues the original window-loading task.
	intent.reuse, intent.reveal = nil, true
	return a.applyHistorySelection(e, intent)
}
