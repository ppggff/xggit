package app

// Cross-feature coordination. Pair the immutable selection with the current
// owner and table projection.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/graph"
)

type historyProjectionState struct {
	mergeSource             history.CommitKey
	commitCount, mergeCount int
	mergeIDs                []string
	rows                    history.RowsKey
	count                   int
	historyGeneration       uint64
	projection              uint64
	index                   *graph.CommitIndex
}

func historyProjection(p *page) *historyProjectionState {
	r := &p.historyProjection
	p.commandIdentity()
	first := p.timeline.RowsKey()
	rowsChanged := r.index == nil || r.rows != first || r.count != p.timeline.Visible()
	if rowsChanged || r.historyGeneration != p.primaryJob.Seq {
		r.historyGeneration = p.primaryJob.Seq
		r.projection++
	}
	if rowsChanged {
		r.rows, r.count = first, p.timeline.Visible()
		r.index = p.timeline.RowIndex()
	}
	return r
}

func historyProjectionToken(p *page) string {
	r := historyProjection(p)
	return fmt.Sprintf("projection:%d:%d", p.commandInstance, r.projection)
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

func (a *App) historySelectionPage(args cmdexec.Args) (*session, *page, error) {
	return a.commandOwnerPageByID(args, func(p *page) bool { return p.historyState() != nil })
}

func (p *page) selectedProjection() history.Projection {
	v := history.Projection{State: p.timeline, Instance: p.commandInstance}
	r := &p.historyProjection
	if r.rows == p.timeline.RowsKey() && r.count == p.timeline.Visible() {
		v.Index = r.index
	}
	return v
}
func (a *App) historyTarget(s *session, p *page) cmdkernel.Target {
	p.commandIdentity()
	v := p.selectedProjection()
	v.Owner = a.historyOwner(s, p)
	return v.Target()
}
func (a *App) selectionProjection(s *session, p *page) history.Projection {
	token := historyProjectionToken(p)
	v := p.selectedProjection()
	v.Owner = a.historyOwner(s, p)
	v.Token = token
	return v
}
func (a *App) resolveHistorySelection(args cmdexec.Args) (*historySelectionIntent, error) {
	s, p, err := a.historySelectionPage(args)
	if err != nil {
		return nil, err
	}
	choice, err := a.selectionProjection(s, p).Choose(history.SelectRequest{Repository: args.Repository, Page: args.Page, Mode: args.Mode, Commits: args.Commits, Cursor: args.Cursor, Target: args.Target, ProjectionToken: args.ProjectionToken, SelectionToken: args.SelectionToken, First: args.First, Last: args.Last, Operation: args.Operation, Ranges: args.Ranges}, args.Present)
	if err != nil {
		return nil, err
	}
	return a.bindSelection(s, p, choice), nil
}
func (a *App) bindSelection(s *session, p *page, choice *history.Choice) *historySelectionIntent {
	before, after := choice.Targets()
	intent := &historySelectionIntent{owner: s, page: p, choice: choice, chosen: choice.Commits(), before: before, target: after}
	if len(intent.chosen) == 1 && selectedCommitMatches(p, intent.chosen[0]) {
		intent.ready = detailMatchesSnapshot(p) && !p.detailJob.Busy && !p.fileJob.Busy && p.detailJob.Result != "input_blocked" && p.fileJob.Result != "input_blocked"
		for _, j := range []*cmdexec.Slot{&p.detailJob, &p.fileJob} {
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
	old := p.repo.EmptyTree
	if len(c.Parents) > 0 {
		old = c.Parents[0]
	}
	if c.Shallow {
		old = ""
	}
	return p.timeline.Selected().Len() == 1 && p.timeline.Selected().Has(c.OID) && p.commit.OID == c.OID && p.Comparison.New == c.OID && p.Comparison.Old == old && p.Scope == "" && p.detailJob.Err == "" && p.fileJob.Err == ""
}

func hasSelectedHistory(p *page) bool          { return p.timeline.HasSelection() }
func selectedHistory(p *page) []gitread.Commit { return p.selectedProjection().SelectedCommits() }
