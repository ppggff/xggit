package app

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
	sourceGuard       commandKernelGuard
	sourceRevision    uint64
	sourceFilter      string
}

func (a *App) preparePanelCoordination(e *uiCommandExecution) {
	v := &panelCoordination{navigator: e.dismissNavigator && a.palette, navigatorRevision: a.navigator.revision, navigatorQuery: a.navigator.query, navigatorCategory: a.navigator.category, activity: a.activity.open, activityRevision: a.activity.panelRevision, settings: a.settings, settingsSession: a.settingsSession}
	if e.result.CommandID == "search.replay" && e.lifecycle != nil && e.lifecycle.origin != nil && e.lifecycle.origin.searchRecords.open {
		v.sourceOwner, v.source = e.lifecycle.owner, e.lifecycle.origin
		v.sourceGuard = a.historyOwnerGuard(v.sourceOwner, v.source)
		v.sourceRevision, v.sourceFilter = v.source.searchRecords.revision, v.source.searchRecords.filter
	}
	e.panels = v
	e.kernel.afterCommit = func() { a.coordinateCommittedPanels(e) }
	prior := e.kernel.onTerminal
	e.kernel.onTerminal = func() {
		if prior != nil {
			prior()
		}
		v.source = nil
		v.sourceOwner = nil
		e.panels = nil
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
	if p == nil || p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil || p.historyJob.err != "" || p.detailJob.err != "" {
		return false
	}
	switch p.kind {
	case "todo":
		return true
	case "history", "file", "revision":
		return len(p.commits) > 0 || p.historyJob.completed
	case "blame":
		return len(p.blame) > 0 || p.historyJob.completed
	case "tag":
		return p.tag != nil
	case "artifact":
		return p.hasSource()
	case "search":
		return p.historyJob.completed
	default:
		return p.hasSource() || p.hasDiff() || p.detailJob.completed
	}
}

func (a *App) coordinateCommittedPanels(e *uiCommandExecution) {
	v := e.panels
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
	if e.kernel.result.Error != nil {
		return
	}
	for v.through < uint64(len(e.kernel.result.Receipts)) {
		r := e.kernel.result.Receipts[v.through]
		v.through++
		for _, effect := range r.Effects {
			if v.navigator && (e.themeImport != nil && effect.Kind == "theme.imported" || e.export != nil && effect.Kind == "file.exported") {
				v.navigator = false
				if a.palette && a.navigator.revision == v.navigatorRevision && a.navigator.query == v.navigatorQuery && a.navigator.category == v.navigatorCategory {
					a.coordinatePanelClose(e, "navigator")
				}
			}
			openedUtility := effect.After.Auxiliary != nil && effect.After.Auxiliary.Visible && (effect.After.Auxiliary.Panel == "updates" || effect.After.Auxiliary.Panel == "diagnostics") || e.result.CommandID == "diagnostics.open" && effect.After.LogConsole != nil && effect.After.LogConsole.Open
			if v.settings && openedUtility {
				v.settings = false
				if a.settings && a.settingsSession == v.settingsSession {
					a.coordinatePanelClose(e, "settings")
				}
			}
			closeActivity := openedUtility
			if v.activity && navigationPanelCommand(e.result.CommandID) {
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
			if v.source != nil && effect.Kind == "page.body.ready" && effect.After.Body != nil && effect.After.Body.Status == "ready" {
				a.closeReplayedSearchRecords(e, v)
			}
			a.coordinateToolbarUse(e, effect)
		}
	}
}

func (a *App) closeReplayedSearchRecords(e *uiCommandExecution, v *panelCoordination) {
	p, s := v.source, v.sourceOwner
	v.source = nil
	if !p.searchRecords.open || p.searchRecords.revision != v.sourceRevision || p.searchRecords.filter != v.sourceFilter {
		return
	}
	live := a.liveHistoryGuard(&historySelectionIntent{owner: s, page: p})
	if !v.sourceGuard.matches(live) {
		return
	}
	before := commandKernelTarget{Owner: v.sourceGuard.Owner, Presentation: &commandKernelPresentation{Kind: "panel", Field: "search-records", Visible: true}}
	after := before.clone()
	after.Presentation.Visible = false
	if err := e.kernel.commitGuard(v.sourceGuard, live, []commandKernelEffect{{Kind: "panel.closed", Before: before, After: after}}, func() UIStateToken {
		p.searchRecords.open = false
		p.searchRecords.revision++
		return a.uiStateToken()
	}); err != nil {
		e.fail("coordination_failed", err.Error())
	}
}
