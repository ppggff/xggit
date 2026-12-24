package app

import "xggit/internal/feature"

import "xggit/internal/cmdexec"

import "xggit/internal/cmdkernel"

// Optional UI consequences are armed at admission. Reopening the panel or
// editing its input after admission revokes that old dismissal intent.
type panelCoordination struct {
	toolbarRecorded   bool
	navigator         bool
	navigatorRevision uint64
	navigatorQuery    string
	navigatorCategory string
	through           uint64
	settings          bool
	settingsSession   uint64
	activity          bool
	activityRevision  uint64
	sourceOwner       *session
	source            *page
	sourceGuard       cmdkernel.Guard
	sourceRevision    uint64
	sourceFilter      string
}

func panelsOf(e *cmdexec.Execution) *panelCoordination { return cmdexec.ValueOf[panelCoordination](e) }

func (a *App) preparePanelCoordination(e *cmdexec.Execution) {
	v := &panelCoordination{navigator: e.DismissSource && a.palette, navigatorRevision: a.navigator.revision, navigatorQuery: a.navigator.query, navigatorCategory: a.navigator.category, activity: a.activity.open, activityRevision: a.activity.panelRevision, settings: a.settings, settingsSession: a.settingsSession}
	if e.Result.CommandID == "search.replay" && lifecycleOf(e) != nil && lifecycleOf(e).origin != nil && lifecycleOf(e).origin.searchRecords.open {
		v.sourceOwner, v.source = lifecycleOf(e).owner, lifecycleOf(e).origin
		v.sourceGuard = a.historyOwnerGuard(v.sourceOwner, v.source)
		v.sourceRevision, v.sourceFilter = v.source.searchRecords.revision, v.source.searchRecords.filter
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

func navigationPanelCommand(id string) bool {
	switch id {
	case "repo.open", "repo.activate", "worktree.activate", "page.activate", "navigation.recent.open", "history.locate", "file.history", "file.blame", "tag.open", "sidebar.navigate":
		return true
	}
	return false
}

func panelNavigationReady(p *page) bool {
	if p == nil || p.restoreUnfinished() || p.historyJob.Err != "" || p.detailJob.Err != "" {
		return false
	}
	switch p.kind {
	case "todo":
		return true
	case "history", "file", "revision":
		return len(p.commits) > 0 || p.historyJob.Completed
	case "blame":
		return p.blame.Shown()
	case "tag":
		return p.tag != nil
	case "artifact":
		return p.hasSource()
	case "search":
		return p.historyJob.Completed
	default:
		return p.hasSource() || p.hasDiff() || p.detailJob.Completed
	}
}

func (a *App) coordinateCommittedPanels(e *cmdexec.Execution) {
	v := panelsOf(e)
	if v == nil || a.commands.active != e {
		return
	}
	a.coordinateSSHOpenCompletion(e)
	a.retireSharedProfiles(e)
	a.retireExecutionConfiguration(e)
	a.retireVersionFileActivations(e)
	a.coordinateVersionFilesContext(e)
	a.coordinateFixedFileRestore(e)
	a.coordinateCatalogActivation(e)
	a.coordinateCatalogReload(e)
	a.coordinateCatalogWrite(e)
	a.coordinateCatalogSource(e)
	if e.Kernel.Result.Error != nil {
		return
	}
	for v.through < uint64(len(e.Kernel.Result.Receipts)) {
		r := e.Kernel.Result.Receipts[v.through]
		v.through++
		for _, effect := range r.Effects {
			if v.navigator && (themeImportOf(e) != nil && effect.Kind == "theme.imported" || exportOf(e) != nil && effect.Kind == "file.exported") {
				v.navigator = false
				if a.palette && a.navigator.revision == v.navigatorRevision && a.navigator.query == v.navigatorQuery && a.navigator.category == v.navigatorCategory {
					a.coordinatePanelClose(e, "navigator")
				}
			}
			openedUtility := feature.PanelFact.In(effect.After) != nil && feature.PanelFact.In(effect.After).Visible && (feature.PanelFact.In(effect.After).Panel == "updates" || feature.PanelFact.In(effect.After).Panel == "diagnostics") || e.Result.CommandID == "diagnostics.open" && logConsoleFact.In(effect.After) != nil && logConsoleFact.In(effect.After).Open
			if v.settings && openedUtility {
				v.settings = false
				if a.settings && a.settingsSession == v.settingsSession {
					a.coordinatePanelClose(e, "settings")
				}
			}
			closeActivity := openedUtility
			if v.activity && navigationPanelCommand(e.Result.CommandID) {
				s, p := a.navigationEffectPage(effect.After)
				if s != nil && s == a.current() && p == s.current() && panelNavigationReady(p) {
					switch effect.Kind {
					case "page.activated", "repository.activated", "repository.installed", "worktree.activated", "history.location.applied", "page.body.ready", "tag.loaded":
						closeActivity = true
					}
				}
			}
			if v.activity && closeActivity {
				v.activity = false
				if a.activity.open && a.activity.panelRevision == v.activityRevision {
					a.coordinatePanelClose(e, "activity")
				}
			}
			if v.source != nil && effect.Kind == "page.body.ready" && bodyFact.In(effect.After) != nil && bodyFact.In(effect.After).Status == "ready" {
				a.closeReplayedSearchRecords(e, v)
			}
			a.coordinateToolbarUse(e, effect)
		}
	}
}

func (a *App) closeReplayedSearchRecords(e *cmdexec.Execution, v *panelCoordination) {
	p, s := v.source, v.sourceOwner
	v.source = nil
	if !p.searchRecords.open || p.searchRecords.revision != v.sourceRevision || p.searchRecords.filter != v.sourceFilter {
		return
	}
	live := a.liveHistoryGuard(&historySelectionIntent{owner: s, page: p})
	if !v.sourceGuard.Matches(live) {
		return
	}
	before := cmdkernel.Target{Owner: v.sourceGuard.Owner, Facts: cmdkernel.Facts{presentationFact.Of(&presentationSummary{Kind: "panel", Field: "search-records", Visible: true})}}
	after := before.Clone()
	presentationFact.In(after).Visible = false
	if err := e.Kernel.CommitGuard(v.sourceGuard, live, []cmdkernel.Effect{{Kind: "panel.closed", Before: before, After: after}}, func() cmdkernel.StateToken {
		p.searchRecords.open = false
		p.searchRecords.revision++
		return a.uiStateToken()
	}); err != nil {
		e.Fail("coordination_failed", err.Error())
	}
}
