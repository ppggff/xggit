package app

import (
	"fmt"
	"regexp"
	"slices"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/searchterm"
)

// historyMatchers keep the compiled highlights of the applied query, each with
// the conditions it was compiled from.
type historyMatchers struct {
	fieldKey, termsKey string
	field              *regexp.Regexp
	terms              map[string]*regexp.Regexp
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

func (p *page) historyFieldMatcher(field string) *regexp.Regexp {
	q := p.query
	if q.Kind != "提交" && !(q.Kind == "提交信息" && field == "subject") && !(q.Kind == "作者" && field == "author") {
		return nil
	}
	key := fmt.Sprintf("%t:%s", q.Regexp, q.Text)
	if key != p.historyMatchers.fieldKey {
		p.historyMatchers.fieldKey = key
		p.historyMatchers.field = searchterm.Matcher(q.Text, q.Regexp)
	}
	return p.historyMatchers.field
}

func (p *page) cachedHistoryHighlights(key string, terms []gitread.HistoryTerm) map[string]*regexp.Regexp {
	if p.historyMatchers.termsKey != key {
		p.historyMatchers.termsKey = key
		p.historyMatchers.terms = searchterm.Highlights(terms)
	}
	return p.historyMatchers.terms
}

// shownHistorySearch is the search the page displays: the field's text, or the
// applied search while the field holds something that is not a plain search.
// It describes the page for undo and snapshots. Reads never start from it.
func shownHistorySearch(p *page) (text, kind string, regexp bool) {
	d, q := p.draft, p.query
	if p.draftIsExpression() || q.Kind == gitread.ExpressionKind && d.Kind() != gitread.ExpressionKind || d.Kind() == "提交 ID / 引用" || d.Kind() == "版本代码" {
		return q.Text, q.Kind, q.Regexp
	}
	return d.Text(), d.Kind(), d.Regexp()
}
