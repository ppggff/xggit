package app

// Cross-feature coordination. Bind history inverses to the applied filter, selected
// references and page reading.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/history"
	"xggit/internal/feature/undo"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

type filterState = history.Filter

func cloneFlags(v map[string]bool) map[string]bool {
	r := map[string]bool{}
	for k, on := range v {
		if on {
			r[k] = true
		}
	}
	return r
}
func filterQuery(q gitread.Query) gitread.Query { return historyread.FilterQuery(q) }
func currentFilter(s *session, p *page) filterState {
	q := p.timeline.Query()
	q.Follow = p.timeline.Follow()
	source := p.SourceRevision()
	if hasHistory(p) {
		source = ""
	} // Displayed blob revision is not a query owner.
	scope := []string{string(p.Kind()), p.repo.Path, source}
	// Tips identify a frozen page. Elsewhere they only resolve the references.
	if p.Kind().Traits().ScopedHistory && !p.dynamicReferences() {
		scope = append(scope, p.timeline.Tips()...)
	}
	return filterState{ReferenceMode: p.timeline.ReferenceMode(), Context: scope, Query: filterQuery(q), Included: cloneFlags(p.timeline.Included()), Hidden: cloneFlags(p.timeline.Hidden())}
}

// appliedFilter describes the displayed list. The selected references can
// differ from it after a scope read fails or is canceled.
func appliedFilter(s *session, p *page) filterState {
	v, applied := currentFilter(s, p), p.historyBaseline(s)
	v.ReferenceMode, v.Included, v.Hidden = applied.ReferenceMode, applied.Included, applied.Hidden
	return v
}

func sameFilterState(a, b filterState) bool { return history.SameFilter(a, b) }
func installedFilterState(q gitread.Query, requested filterState) filterState {
	requested.Query = filterQuery(q)
	return requested
}

func cloneFilterState(v *filterState) *filterState {
	if v == nil {
		return nil
	}
	out := *v
	out.Query = v.Query.Clone()
	out.Context = append([]string(nil), v.Context...)
	out.Included, out.Hidden = cloneFlags(v.Included), cloneFlags(v.Hidden)
	return &out
}

type historyInverse struct{ history.Inverse }

func (r historyInverse) ready(_ *App, s *session, c undoCommand, redo bool) string {
	p := findUndoPage(s, c.PageID)
	if p == nil || p.repo.Path != c.Worktree || p.restorePending() || p.primaryJob.Busy {
		return "目标历史不可用或正在加载"
	}
	expected := c.After
	if redo {
		expected = c.Before
	}
	if r.ScopeOnly() {
		return r.Blocked(p.historyBaseline(s), expected, p.dynamicReferences())
	}
	return r.Blocked(appliedFilter(s, p), expected, p.dynamicReferences())
}
func (r historyInverse) target(_ *App, s *session, c undoCommand, t *cmdkernel.Target) {
	p := findUndoPage(s, c.PageID)
	if p == nil {
		return
	}
	r.describe(t, appliedFilter(s, p))
}
func (r historyInverse) describe(t *cmdkernel.Target, f filterState) {
	if r.ScopeOnly() {
		scope := referenceScopeValue(f.Included, f.Hidden, f.ReferenceMode)
		referenceScopeFact.Set(t, &scope)
		undo.UndoFact.In(*t).StateKey = scope.Key
	} else {
		undo.UndoFact.In(*t).StateKey = cmdkernel.Key(f)
	}
}

type historyReplay struct {
	rule   historyInverse
	target filterState
	query  gitread.Query
}

func (r historyInverse) prepareInverse(a *App, v *undoReplayIntent) (inversePlan, error) {
	s, c := v.owner, v.command
	p := findUndoPage(s, c.PageID)
	if p == nil {
		return nil, fmt.Errorf("原逆向页面已关闭")
	}
	v.page, v.reads = p, true
	target := c.Before
	if v.redo {
		target = c.After
	}
	var tips []string
	if p.dynamicReferences() {
		tips = history.ReferenceTips(p.repo, s.refs, s.worktrees, target.ReferenceMode, target.Included, target.Hidden)
	} else {
		tips = p.timeline.Tips()
	}
	return &historyReplay{r, target, r.Query(p.timeline, target, tips, a.historyBatchSize())}, nil
}
func (r *historyReplay) applyInverse(a *App, e *cmdexec.Execution, v *undoReplayIntent) error {
	s, p := v.owner, v.page
	s.bindUndoRead(p)
	a.historyMode(s, p, false, a.prefs.HistoryBatch == 0, r.query)
	return nil
}
func requestedUndoFilter(v *undoReplayIntent, current filterState) filterState {
	if r, ok := v.plan.(*historyReplay); ok {
		return r.rule.Requested(current, r.target)
	}
	return current
}
func (a *App) prepareUndoHistoryPublication(e *cmdexec.Execution, p *page) (cmdkernel.Effect, func(), error) {
	v := undoOf(e)
	if v != nil && v.page == p && !v.applied {
		if r, ok := v.plan.(*historyReplay); ok {
			after := v.before.Clone()
			r.rule.describe(&after, r.target)
			return a.prepareUndoMove(e, after, func() {})
		}
	}
	return cmdkernel.Effect{}, nil, fmt.Errorf("缺少逆向历史发布合同")
}
func installUndoHistoryState(v *undoReplayIntent) {
	r := v.plan.(*historyReplay)
	v.page.timeline = r.rule.Install(v.page.timeline, r.target)
}
