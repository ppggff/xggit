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
	"xggit/internal/preferences"
)

type filterState = history.Filter

func (p *page) filterOwner() history.FilterPage {
	var worktree string
	if p.repo != nil {
		worktree = p.repo.Path
	}
	return history.FilterPage{Kind: p.Kind(), Worktree: worktree, Source: p.SourceRevision()}
}
func currentFilter(s *session, p *page) filterState {
	return p.timeline.CurrentFilter(p.filterOwner())
}

// appliedFilter describes the displayed list. The selected references can
// differ from it after a scope read fails or is canceled.
func appliedFilter(s *session, p *page) filterState {
	return p.timeline.DisplayedFilter(p.filterOwner())
}

type historyInverse struct{ history.Inverse }

func (r historyInverse) ready(_ *App, s *session, c undoCommand, redo bool) string {
	p := findUndoPage(s, c.PageID)
	if p == nil || p.repo.Path != c.Worktree || p.restorePending() || p.primaryJob.Busy {
		return history.UnavailableHistory
	}
	return r.CheckReplay(p.timeline, p.filterOwner(), c.Before, c.After, redo)
}
func (r historyInverse) target(_ *App, s *session, c undoCommand, t *cmdkernel.Target) {
	p := findUndoPage(s, c.PageID)
	if p == nil {
		return
	}
	r.describe(t, appliedFilter(s, p))
}
func (r historyInverse) describe(t *cmdkernel.Target, f filterState) {
	key := r.BindFilter(t, f)
	undo.UndoFact.In(*t).StateKey = key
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
	target, q := r.Replay(p.timeline, p.Kind(), c.Before, c.After, v.redo, preferences.HistoryPageSize(a.prefs.HistoryBatch), p.repo, s.refs, s.worktrees)
	return &historyReplay{r, target, q}, nil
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
