package app

// Cross-feature coordination. Resolve panel handoffs and their effects before applying a
// cross-panel command.

import (
	"context"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/panels"
)

// Optional UI consequences are armed at admission. Reopening the panel or
// editing its input after admission revokes that old dismissal intent.
type activityArrival struct {
	owner          *session
	page           *page
	instance       uint64
	focus          navigationFocus
	visit, utility bool
}

type panelCoordination struct {
	activity        *activityArrival
	follow          panels.Follow
	toolbarRecorded bool
	sourceOwner     *session
	source          *page
	replay          panels.Replay
}

func panelsOf(e *cmdexec.Execution) *panelCoordination { return cmdexec.ValueOf[panelCoordination](e) }

func (a *App) observedWindows() panels.Windows {
	return panels.Windows{Navigator: a.navigator.Open(), NavigatorRevision: a.navigator.Revision(), Query: a.navigator.Query(), Category: a.navigator.Category(), Activity: a.activity.State.Open(), ActivitySession: a.activity.State.Session(), Settings: a.settings.State.Open(), SettingsSession: a.settings.State.Session()}
}

func (a *App) preparePanelCoordination(e *cmdexec.Execution) {
	windows := a.observedWindows()
	v := &panelCoordination{follow: panels.Admit(windows, e.DismissSource)}
	if windows.Activity {
		d := commandSummaryFor(e.Result.CommandID)
		v.activity = &activityArrival{visit: d.activityVisit}
		e.Kernel.BeforeSuccess = func() { a.finishActivityArrival(e, v) }
	}
	if panels.FollowReplay(e.Result.CommandID) {
		if l := lifecycleOf(e); l != nil && l.origin != nil && l.origin.searchPanel.Open() {
			v.sourceOwner, v.source = l.owner, l.origin
			v.replay = panels.BindReplay(a.historyOwnerGuard(v.sourceOwner, v.source), v.source.searchPanel.Changes(), v.source.searchPanel.Filter())
		}
	}
	e.Attach(v)
	e.Kernel.AfterCommit = func() { a.coordinateCommittedPanels(e) }
	prior := e.Kernel.OnTerminal
	e.Kernel.OnTerminal = func() {
		if prior != nil {
			prior()
		}
		v.source = nil
		v.sourceOwner = nil
		cmdexec.Detach[panelCoordination](e)
	}
}

func panelNavigationReady(p *page) bool {
	if p == nil || p.restoreUnfinished() || p.primaryJob.Err != "" || p.detailJob.Err != "" {
		return false
	}
	return p.behavior().settled(p)
}

func (a *App) coordinateCommittedPanels(e *cmdexec.Execution) {
	v := panelsOf(e)
	if v == nil || a.commands.active != e {
		return
	}
	a.coordinateSSHOpening(e)
	a.connections.Retire(e.Result.RequestID)
	a.retireFileChoices(e)
	if err := a.versions.Follow(a.versionsHost(), e); err != nil {
		e.Fail("coordination_failed", err.Error())
	}
	a.coordinateFixedFileRestore(e)
	a.coordinateCatalogActivation(e)
	a.coordinateCatalogReload(e)
	a.coordinateCatalogWrite(e)
	a.coordinateCatalogSource(e)
	if e.Kernel.Result.Error != nil {
		return
	}
	for {
		effects, ok := v.follow.Next(e.Kernel.Result.Receipts)
		if !ok {
			return
		}
		for _, effect := range effects {
			live := a.observedWindows()
			if v.follow.DismissNavigator(effect.Kind, live) {
				a.coordinatePanelClose(e, "navigator")
				live = a.observedWindows()
			}
			console := logs.ConsoleFact.In(effect.After)
			utility := panels.OpenedUtility(e.Result.CommandID, effect.After, console != nil && console.Open)
			if v.follow.DismissSettings(utility, live) {
				a.coordinatePanelClose(e, "settings")
				live = a.observedWindows()
			}
			if arrival := v.activity; arrival != nil {
				arrival.utility = arrival.utility || utility
				if arrival.visit {
					a.observeActivityArrival(arrival, feature.PublishedPage(effect))
				}
			}
			if v.source != nil && panels.ReplayReady(effect) {
				a.closeReplayedSearchRecords(e, v)
			}
			a.coordinateToolbarUse(e, effect, console != nil && console.Open)
		}
	}
}

func (a *App) closeReplayedSearchRecords(e *cmdexec.Execution, v *panelCoordination) {
	p, s := v.source, v.sourceOwner
	v.source = nil
	guard, ok := v.replay.Match(p.searchPanel.Open(), p.searchPanel.Changes(), p.searchPanel.Filter())
	if !ok {
		return
	}
	live := a.liveHistoryGuard(s, p)
	if !guard.Matches(live) {
		return
	}
	next, effect := p.searchPanel.CloseAfterReplay(guard.Owner)
	if err := e.Kernel.CommitRelated("search-records", guard, live, []cmdkernel.Effect{effect}, func() cmdkernel.StateToken {
		p.installSearchPanel(next)
		return a.uiStateToken()
	}); err != nil {
		e.Fail("coordination_failed", err.Error())
	}
}

// An arrival hands over an existing or a new page. Hold the instance and
// foreground lifetime, not just a saved ID. A later content delivery by
// itself is never a new activation.
func (a *App) observeActivityArrival(v *activityArrival, result feature.PageResult) {
	if result.Failed {
		v.page = nil
		return
	}
	if !result.Handoff {
		return
	}
	s, p := a.navigationEffectPage(result.Address)
	v.page = nil
	if !a.foregroundPage(s, p) {
		return
	}
	v.owner, v.page, v.instance, v.focus = s, p, p.commandInstance, a.navigationFocus()
}

func (v *activityArrival) current(a *App) bool {
	return v != nil && v.page != nil && v.page.commandInstance == v.instance &&
		a.navigationFocus() == v.focus && a.foregroundPage(v.owner, v.page)
}

// A reused page can still be loading, from startup or another visit.
// Only the current activity session may need an additional observer.
// Its observer runs before the next stage starts. Inspect the next slot
// back on the owner thread, after that generation's delivery has finished.
func (a *App) awaitActivityArrival(e *cmdexec.Execution) {
	v := panelsOf(e)
	if v == nil || !v.activity.current(a) || a.win == nil && a.uiPost == nil {
		return
	}
	reader := readingJob(v.activity.page)
	if reader == nil {
		return
	}
	live := a.observedWindows()
	if !v.follow.HasActivity(live) {
		return
	}
	// An existing producer already owes the visible session this same
	// arrival. Do not duplicate its wait or start a second content read.
	if task := reader.Command; task != nil {
		other := panelsOf(task.Execution)
		if other != nil && other.activity.current(a) && other.follow.HasActivity(live) {
			return
		}
	}
	done := readingCompletion(reader)
	a.localTask(&cmdexec.Slot{}, "wait-reading-page", func(ctx context.Context) (func(), error) {
		err := pages.WaitForReader(ctx, done)
		return func() {
			// A failed independent read does not undo the activation.
			if err != nil {
				v.activity.page = nil
				return
			}
			a.awaitActivityArrival(e)
		}, nil
	})
}

func (a *App) finishActivityArrival(e *cmdexec.Execution, v *panelCoordination) {
	dest := v.activity
	ready := dest.utility || dest.current(a) && panelNavigationReady(dest.page)
	if !a.closing && v.follow.DismissActivity(ready, a.observedWindows()) {
		a.coordinatePanelClose(e, "activity")
	}
}
