package app

// Cross-feature coordination. Resolve panel handoffs and their effects before applying a
// cross-panel command.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/panels"
)

// Optional UI consequences are armed at admission. Reopening the panel or
// editing its input after admission revokes that old dismissal intent.
type panelCoordination struct {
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
	v := &panelCoordination{follow: panels.Admit(a.observedWindows(), e.DismissSource)}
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
			if v.follow.DismissActivity(utility, e.Result.CommandID, effect.Kind, live, func() bool {
				s, p := a.navigationEffectPage(feature.PublishedPage(effect).Address)
				return s != nil && s == a.current() && p == s.current() && panelNavigationReady(p)
			}) {
				a.coordinatePanelClose(e, "activity")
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
	if err := e.Kernel.CommitGuard(guard, live, []cmdkernel.Effect{effect}, func() cmdkernel.StateToken {
		p.installSearchPanel(next)
		return a.uiStateToken()
	}); err != nil {
		e.Fail("coordination_failed", err.Error())
	}
}
