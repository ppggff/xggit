package app

// Cross-feature coordination. Observe history searches and submit the same navigation
// commands.

import (
	"time"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/history"

	"xggit/internal/automation"
)

func cliBackground(s *session, p *page) cli.Data {
	e := p.enrich.state
	v := e.Progress()
	return cli.BackgroundSearch{Paused: s.suspension.Paused(), Reading: p.historyFilter().Reading, Current: e.Current(p.historyIndex), Hidden: e.Hidden(), Complete: v.Complete,
		Done: v.Done, Total: v.Total, Attempt: v.Attempt, Failure: v.Failure, Retry: v.Retry}.Describe(func() string { _, _, action := p.backgroundStatus(s, time.Now()); return action })
}

func cliFilter(f history.FilterStatus, p *page) cli.FilterView[UIHistoryWindow] {
	w := historyWindow(p)
	v := cli.FilterView[UIHistoryWindow]{Status: f.Status, Action: f.Action, Window: w}
	if w != nil {
		v.Known, v.Total = w.TotalKnown, w.Total
	}
	if f.Failure != nil {
		v.Failure = &f.Failure.Error
	}
	return v
}

func (l historyLocateState) cliLocate() cli.LocateView {
	return cli.LocateView{Status: l.Status, Action: l.Action, Failure: l.Failure, Incomplete: l.Incomplete()}
}

func cliHistorySearch(s *session, p *page, view cliUIFindView) cli.Data {
	q := cli.HistorySearch[UIHistoryWindow]{Filter: cliFilter(p.historyFilter(), p), Query: p.timeline.Query(), Progress: p.filterProgress, Enabled: p.timeline.Find().Enabled}
	if r := p.queries.Requested(); r != nil {
		q.Requested = &cli.RequestedFilter{Kind: r.Kind, Status: r.Status, Query: r.Query}
	}
	l := p.historyLocate()
	q.Locate, q.Terms, q.Scan, q.Invalid = l.cliLocate(), l.Terms(), l.Progress, l.DraftError()
	return q.Describe(view, cliBackground(s, p))
}

func (a *App) cliHistoryCommand(s *session, p *page, r *automation.UIFindRequest) (string, cli.HistoryInput, error) {
	return cli.HistoryCommand(a.repositoryCommandKey(s), p.ID(), r, p.enrich.state.Progress().Generation,
		func() string { return p.historyFilter().Action }, func() cli.HistoryInput {
			job := a.cancelArguments(p.jobRefs(s)[pageHistorySlot])
			return cli.HistoryInput{Job: job.Job, Generation: job.Generation, Repository: job.Repository, Page: job.Page}
		})
}
