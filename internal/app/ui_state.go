package app

// Cross-feature coordination. Observe an ordered workspace without executing commands.

import (
	"xggit/internal/feature/cli"
)

// UIState must run on the UI thread. It snapshots descriptors, never Git bodies,
// editor buffers, preferences secrets, or transient tooltip/menu windows.
func (a *App) UIState() UIStateSnapshot { return a.observeUIState(true) }

type uiObservationMode = cli.Mode

const (
	observeTokenOnly   = cli.TokenOnly
	observeForPanel    = cli.ForPanel
	observePublicState = cli.PublicState
)

type pageCollections = cli.Collections
type uiStateObservation = cli.Observation[UIStateSnapshot]

func (a *App) observeUIState(full bool) UIStateSnapshot {
	if full {
		return a.observeState(observePublicState).State
	}
	return a.observeState(observeTokenOnly).State
}

// Traverse each live repository and page once, in tab order. All summary
// functions share one frame for this call only. No owner pointer crosses the
// query boundary. The nil collection for an empty workspace is significant.
func (a *App) observeState(mode uiObservationMode) uiStateObservation {
	commands := a.commandObservationSpecs()
	run := a.commandRun()
	out := uiStateObservation{Builtins: commands.Builtins}
	v := &out.State
	v.Repositories = make([]UIRepositoryState, 0, a.sessions.Len())
	frame := appSummary{app: a, state: v, commands: commands, mode: mode}
	observations.application.Fill(&frame)
	labels := repositoryLabels(a.sessions)
	var repo repositorySummary
	var pageView pageSummary
	summary := observations.workspace.Collect(mode, cli.WorkspaceSource[repositorySummary, pageSummary, displayTarget]{
		Repositories: a.sessions.Len(),
		PageCount: func(i int) int {
			s := a.sessions.At(i)
			if s.repo == nil {
				return -1
			}
			return s.pages.Len()
		},
		Repository: func(i, count int) *repositorySummary {
			s := a.sessions.At(i)
			v.Repositories = append(v.Repositories, UIRepositoryState{DisplayLabel: labels[s], Pages: make([]UIPageState, 0, count)})
			repo = repositorySummary{frame: &frame, owner: s, state: &v.Repositories[len(v.Repositories)-1]}
			return &repo
		},
		Identity: func(r *repositorySummary) (string, bool) { return r.state.ID, r.state.Active },
		Page: func(i int) *pageSummary {
			s := repo.owner
			repo.state.Pages = append(repo.state.Pages, UIPageState{})
			pageView = pageSummary{frame: &frame, repository: &repo, target: observationTarget{s, s.pages.At(i)}, state: &repo.state.Pages[i]}
			return &pageView
		},
		Result: func(p *pageSummary) (string, bool, pageCollections, displayTarget) {
			return p.target.page.ID(), p.state.Active, p.collections, displayTarget{p.target, p.state}
		},
	})
	v.ActiveRepository, v.ActivePage, out.Collections = summary.Repository, summary.Page, summary.Collections
	observations.mask.Fill(&frame)
	v.Token = a.observeRevision(run, &out)
	observations.unmask.Fill(&frame)
	if mode == observeTokenOnly {
		v.Commands = nil
		return out
	}
	observations.display.Fill(&frame)
	observations.workspace.Display(summary, func(v displayTarget) *pageSummary {
		pageView = pageSummary{frame: &frame, target: v.target, state: v.state}
		return &pageView
	})
	return out
}
