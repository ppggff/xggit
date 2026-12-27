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
	out := uiStateObservation{Builtins: commands.builtins}
	v := &out.State
	v.Repositories = make([]UIRepositoryState, 0, a.sessions.Len())
	frame := appSummary{app: a, state: v, commands: commands, mode: mode}
	observations.application.Fill(&frame)
	var count int
	for _, s := range a.sessions.All() {
		if s.repo != nil {
			count += s.pages.Len()
		}
	}
	var targets []observationTarget
	if count > 0 {
		out.Collections = make([]pageCollections, 0, count)
		if mode != observeTokenOnly {
			targets = make([]observationTarget, 0, count)
		}
	}
	labels := repositoryLabels(a.sessions)
	var repo repositorySummary
	var pageView pageSummary
	for _, s := range a.sessions.All() {
		if s.repo == nil {
			continue
		}
		v.Repositories = append(v.Repositories, UIRepositoryState{DisplayLabel: labels[s], Pages: make([]UIPageState, 0, s.pages.Len())})
		r := &v.Repositories[len(v.Repositories)-1]
		repo = repositorySummary{frame: &frame, owner: s, state: r}
		observations.repository.Fill(&repo)
		if r.Active {
			v.ActiveRepository = r.ID
		}
		for _, p := range s.pages.All() {
			r.Pages = append(r.Pages, UIPageState{})
			item := &r.Pages[len(r.Pages)-1]
			pageView = pageSummary{frame: &frame, repository: &repo, target: observationTarget{s, p}, state: item}
			observations.page.Fill(&pageView)
			out.Collections = append(out.Collections, pageView.collections)
			if mode != observeTokenOnly {
				targets = append(targets, pageView.target)
			}
			if r.Active && item.Active {
				v.ActivePage = p.id
			}
		}
		observations.afterPages.Fill(&repo)
	}
	observations.mask.Fill(&frame)
	v.Token = a.observeRevision(run, &out)
	observations.unmask.Fill(&frame)
	if mode == observeTokenOnly {
		v.Commands = nil
		return out
	}
	observations.display.Fill(&frame)
	index := 0
	for ri := range v.Repositories {
		r := &v.Repositories[ri]
		for pi := range r.Pages {
			pageView = pageSummary{frame: &frame, target: targets[index], state: &r.Pages[pi]}
			observations.displayPage.Fill(&pageView)
			index++
		}
	}
	return out
}
