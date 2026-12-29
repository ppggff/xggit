package app

// Cross-feature coordination. Pair the immutable selection with the current owner and table
// projection.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
)

func historyProjection(p *page) *history.RowProjection {
	p.commandIdentity()
	return p.historyProjection.Observe(p.timeline, p.primaryJob.Seq, p.commandInstance)
}

func historyProjectionToken(p *page) string {
	r := historyProjection(p)
	return r.Token()
}

func historySelectionToken(p *page) string {
	p.commandIdentity()
	return p.timeline.SelectionToken(p.commandInstance)
}

type historySelectionIntent struct {
	owner  *session
	page   *page
	choice *history.Choice
	chosen []gitread.Commit // At most two, never retain a large selected set in results.

	before cmdkernel.Target
	target cmdkernel.Target
	reuse  *cmdexec.Execution
	ready  bool
	reveal bool
}

func selectionOf(e *cmdexec.Execution) *historySelectionIntent {
	return cmdexec.ValueOf[historySelectionIntent](e)
}

func (a *App) historySelectionPage(owner cmdexec.Address) (*session, *page, error) {
	return a.commandOwnerPageByID(owner, func(p *page) bool { return p.historyState() != nil })
}

func (p *page) selectedProjection() history.Projection {
	return p.historyProjection.Selected(p.timeline, p.commandInstance)
}
func (a *App) historyTarget(s *session, p *page) cmdkernel.Target {
	p.commandIdentity()
	return p.selectedProjection().Bound(a.historyOwner(s, p), "").Target()
}
func (a *App) selectionProjection(s *session, p *page) history.Projection {
	token := historyProjectionToken(p)
	return p.selectedProjection().Bound(a.historyOwner(s, p), token)
}
func (a *App) resolveHistorySelection(args history.SelectRequest) (*historySelectionIntent, error) {
	host := historyHost{featureHost: featureHost{a}}
	choice, err := args.Resolve(host.SelectionPage)
	if err != nil {
		return nil, err
	}
	return a.bindSelection(host.owner, host.page, choice), nil
}
func (a *App) bindSelection(s *session, p *page, choice *history.Choice) *historySelectionIntent {
	before, after := choice.Targets()
	intent := &historySelectionIntent{owner: s, page: p, choice: choice, chosen: choice.Commits(), before: before, target: after}
	if len(intent.chosen) == 1 && selectedCommitMatches(p, intent.chosen[0]) {
		intent.ready = history.DetailReady(detailMatchesSnapshot(p), p.detailJob.Busy || p.fileJob.Busy, p.detailJob.Result, p.fileJob.Result)
		for _, j := range []*cmdexec.Slot{p.detailReadSlot(), p.fileReadSlot()} {
			if j.Busy && j.Command != nil {
				old := j.Command.Execution
				if selectionOf(old) != nil && !old.Kernel.Reused && old.Kernel.Running() && old.Kernel.Result.Target.Equal(intent.target) && old.Kernel.Guard.Matches(a.historyOwnerGuard(s, p)) {
					intent.reuse = old
					break
				}
			}
		}
	}
	return intent
}

func selectedCommitMatches(p *page, c gitread.Commit) bool {
	return p.timeline.SelectionMatches(c, history.DetailSelection{EmptyTree: p.repo.EmptyTree, Commit: p.CommitID(), Comparison: p.Comparison(), Scope: p.Scope(), DetailError: p.detailJob.Err, FileError: p.fileJob.Err})
}

func hasSelectedHistory(p *page) bool          { return p.timeline.HasSelection() }
func selectedHistory(p *page) []gitread.Commit { return p.selectedProjection().SelectedCommits() }
