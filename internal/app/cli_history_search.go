package app

// Cross-feature coordination. Observe history searches and submit the same navigation
// commands.

import (
	"time"
	"xggit/internal/feature/cli"

	"xggit/internal/automation"
)

func cliBackground(s *session, p *page) cli.Data {
	e := p.enrich.state
	v := e.Progress()
	return cli.BackgroundSearch{Paused: s.suspension.Paused(), Reading: p.historyFilter().reading, Current: e.Current(p.historyIndex), Hidden: e.Hidden(), Complete: v.Complete,
		Done: v.Done, Total: v.Total, Attempt: v.Attempt, Failure: v.Failure, Retry: v.Retry}.Describe(func() string { _, _, action := p.backgroundStatus(s, time.Now()); return action })
}

func (f historyFilterState) cliFilter(p *page) cli.FilterView[UIHistoryWindow] {
	w := historyWindow(p)
	v := cli.FilterView[UIHistoryWindow]{Status: f.status, Action: f.action, Window: w}
	if w != nil {
		v.Known, v.Total = w.TotalKnown, w.Total
	}
	if f.failure != nil {
		v.Failure = &f.failure.Error
	}
	return v
}

func (l historyLocateState) cliLocate() cli.LocateView {
	return cli.LocateView{Status: l.status, Action: l.action, Failure: l.failure, Incomplete: l.incomplete()}
}

func cliHistorySearch(s *session, p *page, view cliUIFindView) cli.Data {
	q := cli.HistorySearch[UIHistoryWindow]{Filter: p.historyFilter().cliFilter(p), Query: p.timeline.Query(), Progress: p.filterProgress, Enabled: p.timeline.Find().Enabled}
	if r := p.queries.Requested(); r != nil {
		q.Requested = &cli.RequestedFilter{Kind: r.Kind, Status: r.Status, Query: r.Query}
	}
	l := p.historyLocate()
	q.Locate, q.Terms, q.Scan, q.Invalid = l.cliLocate(), l.terms, l.progress, l.draftErr
	return q.Describe(view, cliBackground(s, p))
}

func (a *App) cliHistoryCommand(s *session, p *page, r *automation.UIFindRequest) (string, cli.HistoryInput, error) {
	return cli.HistoryCommand(a.repositoryCommandKey(s), p.ID(), r, p.enrich.state.Progress().Generation,
		func() string { return p.historyFilter().action }, func() cli.HistoryInput {
			job := a.cancelArguments(p.jobRefs(s)[pageHistorySlot])
			return cli.HistoryInput{Job: job.Job, Generation: job.Generation, Repository: job.Repository, Page: job.Page}
		})
}
