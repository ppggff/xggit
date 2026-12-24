package app

import "xggit/internal/feature"

import "xggit/internal/cmdexec"

import "xggit/internal/gitread"

// The catalog uses the foreground owner. A bound form supplies its own
// resolved page and arguments without temporarily activating that page.
type availabilityContext struct {
	*App
	owner *session
	page  *page
	args  cmdexec.Args
}
type availabilityRule func(availabilityContext, commandDefinition) (bool, string)
type availabilityProfile struct {
	rules            []availabilityRule
	allowUnavailable bool
}

const (
	availableUserSequence   feature.AvailabilityID = "user-sequence-plan"
	availableBase           feature.AvailabilityID = "base"
	availableObservation    feature.AvailabilityID = "observation"
	availableOutput         feature.AvailabilityID = "command-output"
	availableVersionFiles   feature.AvailabilityID = "version-files"
	availableDiagnostic     feature.AvailabilityID = "diagnostic"
	availableDiagnosticRead feature.AvailabilityID = "diagnostic-read"
	availableDiagnosticOpen feature.AvailabilityID = "diagnostic-open"
	availableContent        feature.AvailabilityID = "content"
	availableUpdates        feature.AvailabilityID = "updates"
	availableCatalogClosure feature.AvailabilityID = "catalog-closure"
	availableSharedProfile  feature.AvailabilityID = "shared-profile"
	availableCatalogPanel   feature.AvailabilityID = "catalog-panel"
	availableCatalog        feature.AvailabilityID = "catalog-write"
	availableCatalogEdit    feature.AvailabilityID = "catalog-edit"
	availableExecution      feature.AvailabilityID = "execution-configuration"
	availableThemeFile      feature.AvailabilityID = "theme-file"
	availableThemeEdit      feature.AvailabilityID = "theme-edit"
	availableThemeDraft     feature.AvailabilityID = "theme-draft"
	availableAnyTask        feature.AvailabilityID = "any-task"
	availablePageCreation   feature.AvailabilityID = "page-creation"
	availablePageClose      feature.AvailabilityID = "page-close"
	availableRepoClose      feature.AvailabilityID = "repository-close"
	availablePageRefresh    feature.AvailabilityID = "page-refresh"
	availablePageCancel     feature.AvailabilityID = "page-cancel"
	availableWorktree       feature.AvailabilityID = "working-tree"
	availableHistoryScope   feature.AvailabilityID = "history-scope"
	availableHistoryInput   feature.AvailabilityID = "history-input"
	availableSettingsOpen   feature.AvailabilityID = "settings-open"
	availableSSHOpen        feature.AvailabilityID = "ssh-open"
	availableSSHHelp        feature.AvailabilityID = "ssh-help"
	availableHistoryFold    feature.AvailabilityID = "history-fold"
	availableHistoryLoad    feature.AvailabilityID = "history-load"
	availableComparisonSwap feature.AvailabilityID = "comparison-swap"
	availableFiles          feature.AvailabilityID = "files"
	availableResult         feature.AvailabilityID = "result-selection"
	availableReading        feature.AvailabilityID = "reading"
	availableQueryRetry     feature.AvailabilityID = "query-retry"
	availableModal          feature.AvailabilityID = "workspace-modal"
	availablePresentation   feature.AvailabilityID = "reading-presentation"
	availableDiff           feature.AvailabilityID = "diff-context"
	availableBack           feature.AvailabilityID = "back"
	availableForward        feature.AvailabilityID = "forward"
	availableUndo           feature.AvailabilityID = "undo"
	availableRedo           feature.AvailabilityID = "redo"
	availableRepositoryOpen feature.AvailabilityID = "repository-open"
	availableRepoBrowse     feature.AvailabilityID = "repository-browse"
	availableRestart        feature.AvailabilityID = "restart"
)

var commandAvailabilityProfiles map[feature.AvailabilityID]availabilityProfile

func availabilityCheck(check func(availabilityContext, commandDefinition) string) availabilityRule {
	return func(a availabilityContext, d commandDefinition) (bool, string) { return false, check(a, d) }
}
func availabilityFinish(check func(availabilityContext, commandDefinition) string) availabilityRule {
	return func(a availabilityContext, d commandDefinition) (bool, string) { return true, check(a, d) }
}
func availableClosing(a availabilityContext, _ commandDefinition) string {
	if a.closing {
		return "应用正在关闭"
	}
	return ""
}
func availableOwner(a availabilityContext, d commandDefinition) string {
	s := a.owner
	if d.repository && (s == nil || s.repo == nil) {
		return "请先打开仓库"
	}
	if d.repository && s.unavailable != nil && !commandAvailabilityProfiles[d.contract.availability].allowUnavailable {
		return "仓库暂不可用，请重试"
	}
	if d.page && a.page == nil {
		return "没有活动页面"
	}
	return ""
}
func availableWindow(a availabilityContext, d commandDefinition) string {
	if d.async && a.win == nil && a.uiPost == nil {
		return "此命令需要应用窗口"
	}
	return ""
}
func availableCatalogWrite(a availabilityContext, _ commandDefinition) string {
	if a.catalog.store == nil || a.catalog.err != "" {
		return "仓库目录不可用"
	}
	if a.catalog.job.Busy {
		return "请等待仓库验证结束，或关闭管理窗口取消"
	}
	if a.openJob.Busy || len(a.openQueue) > 0 {
		return "请等待仓库读取结束"
	}
	return ""
}
func availableDiagnosticWindow(a availabilityContext, _ commandDefinition) string {
	if a.win == nil && a.uiPost == nil {
		return "此命令需要应用窗口"
	}
	return ""
}
func availableDiagnosticTarget(a availabilityContext, d commandDefinition) string {
	return a.diagnosticCommandDisabled(d.ID)
}
func availableVersionFileTarget(a availabilityContext, d commandDefinition) string {
	return a.versionFileCommandDisabled(d.ID)
}
func availableModalTarget(a availabilityContext, _ commandDefinition) string {
	if a.workspaceModalOpen() {
		return "请先关闭当前面板"
	}
	return ""
}

func buildCommandAvailabilityProfiles() map[feature.AvailabilityID]availabilityProfile {
	closing, owner, window := availabilityCheck(availableClosing), availabilityCheck(availableOwner), availabilityCheck(availableWindow)
	base := func(extra ...availabilityRule) availabilityProfile {
		return availabilityProfile{rules: append(append([]availabilityRule{closing, owner}, extra...), window)}
	}
	terminal := func(check func(availabilityContext, commandDefinition) string) availabilityProfile {
		return availabilityProfile{rules: []availabilityRule{closing, availabilityFinish(check)}}
	}
	profiles := map[feature.AvailabilityID]availabilityProfile{
		availableUserSequence: terminal(func(a availabilityContext, d commandDefinition) string { return a.sequenceDisabled(d.ID) }),
		availableBase:         base(),
		availableSSHHelp: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			if !a.ssh.Open {
				return "请先打开 SSH 仓库窗口"
			}
			return ""
		})),
		availableObservation: {rules: []availabilityRule{availabilityFinish(func(availabilityContext, commandDefinition) string { return "" })}},
		availableOutput: {rules: []availabilityRule{availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			if !a.commands.panel.outputLimited {
				return "当前结果无需展开"
			}
			return ""
		}), closing, owner, window}},
		availableVersionFiles:   {rules: []availabilityRule{availabilityCheck(availableVersionFileTarget), closing, owner, window}},
		availableDiagnostic:     {rules: []availabilityRule{closing, availabilityCheck(availableDiagnosticTarget), owner, window}},
		availableDiagnosticRead: {rules: []availabilityRule{closing, availabilityCheck(availableDiagnosticWindow), availabilityCheck(availableDiagnosticTarget), owner, window}},
		availableDiagnosticOpen: {rules: []availabilityRule{closing, availabilityCheck(availableDiagnosticWindow), owner, window}},
		availableContent:        {rules: []availabilityRule{closing, availabilityCheck(func(a availabilityContext, _ commandDefinition) string { return a.contentCommandDisabled() }), owner, window}},
		availableUpdates:        {rules: []availabilityRule{closing, availabilityCheck(func(a availabilityContext, d commandDefinition) string { return a.updateCommandDisabled(d.ID) }), owner, window}},
		availableCatalogClosure: terminal(func(a availabilityContext, _ commandDefinition) string { return a.catalogClosureDisabled() }),
		availableSharedProfile:  terminal(func(a availabilityContext, _ commandDefinition) string { return a.sharedProfileDisabled() }),
		availableCatalogPanel:   terminal(func(a availabilityContext, d commandDefinition) string { return a.catalogPanelDisabled(d.ID) }),
		availableCatalog:        {rules: []availabilityRule{closing, availabilityCheck(availableCatalogWrite), owner, window}},
		availableCatalogEdit:    {rules: []availabilityRule{closing, availabilityCheck(availableCatalogWrite), owner}},
		availableExecution:      terminal(func(a availabilityContext, d commandDefinition) string { return a.executionConfigurationDisabled(d.ID) }),
		availableThemeFile:      terminal(func(a availabilityContext, d commandDefinition) string { return a.themeFileDisabled(d.ID) }),
		availableThemeEdit:      terminal(func(a availabilityContext, d commandDefinition) string { return a.themeEditDisabled(d.ID) }),
		availableThemeDraft: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			if !a.themeEditor.Open {
				return "请先打开主题编辑器"
			}
			if a.chooseJob.Busy {
				return "请等待文件选择结束，或先取消"
			}
			return ""
		})),
		availableAnyTask: terminal(func(a availabilityContext, _ commandDefinition) string {
			for _, ref := range a.commandJobRefs() {
				if ref.job.Busy {
					return ""
				}
			}
			return "当前没有可取消的读取"
		}),
		availablePageCreation: base(availabilityCheck(func(a availabilityContext, d commandDefinition) string {
			s := a.owner
			_, _, err := a.preparePageCreation(d.ID, a.args, s, a.page)
			if err != nil {
				return err.Error()
			}
			return ""
		})),
		availablePageClose: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			if len(closingPageTargets(a.owner, a.page, a.args.Mode)) == 0 {
				if a.args.Mode == "" {
					return "主历史页面不能关闭"
				}
				return "没有可关闭的页面"
			}
			return ""
		})),
		availableRepoClose: base(), availablePageRefresh: base(),
		availablePageCancel: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			s := a.owner
			p := a.page
			if !p.sourceJob.Busy && !p.locationJob.Busy && !p.historyJob.Busy && !p.fileJob.Busy && !p.detailJob.Busy && !p.statsJob.Busy && !p.treeJob.Busy && !(s.recentJob.Busy && jobBelongsToPage(&s.recentJob, p)) && !(s.locateJob.Busy && jobBelongsToPage(&s.locateJob, p)) {
				return "当前没有可取消的读取"
			}
			return ""
		})),
		availableWorktree: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			v := a.owner.repo.Capability(gitread.CapWorkingTree)
			if !v.Available {
				return v.Reason
			}
			return ""
		})),
		availableHistoryScope: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			if a.page == nil || !a.page.dynamicReferences() {
				return "当前页面不支持历史筛选"
			}
			p := a.page
			if p.restoreUnfinished() {
				return "请等待本页历史恢复完成"
			}
			return ""
		})),
		availableHistoryInput: base(availabilityCheck(func(a availabilityContext, d commandDefinition) string {
			p := a.page
			if hasHistory(p) && !p.historyFilter().editable {
				return historyReadingReason
			}
			if !hasHistory(p) && !(d.ID == "history.search" && p.kind == "search") {
				return "当前页面不支持历史筛选"
			}
			return ""
		})),
		availableSettingsOpen: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			if a.git.job.Busy {
				return "请等待 Git 探测结束，或先取消"
			}
			return ""
		})),
		availableSSHOpen: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			if a.openJob.Busy {
				return "请等待仓库读取结束，或先取消"
			}
			return ""
		})),
		availableHistoryFold: {rules: []availabilityRule{closing, owner, availabilityFinish(func(a availabilityContext, _ commandDefinition) string { return historyFoldDisabled(a.page) })}},
		availableHistoryLoad: {rules: []availabilityRule{closing, owner, availabilityFinish(func(a availabilityContext, _ commandDefinition) string {
			mode := a.args.Mode
			if mode == "" {
				mode = "all"
			}
			return historyLoadDisabled(a.page, mode)
		})}},
		availableComparisonSwap: {rules: []availabilityRule{closing, owner, availabilityFinish(func(a availabilityContext, _ commandDefinition) string { return comparisonSwapDisabled(a.page) })}},
		availableFiles: base(availabilityCheck(func(a availabilityContext, d commandDefinition) string {
			p := a.page
			if !readingPage(p) {
				return "当前页面不支持此阅读操作"
			}
			if d.ID == "files.scope" && p.directory == nil {
				return "请先切换到文件树"
			}
			return ""
		})),
		availableResult: base(availabilityCheck(func(a availabilityContext, d commandDefinition) string {
			if a.workspaceModalOpen() {
				return "请先关闭当前面板"
			}
			return resultPageDisabled(a.owner, a.page, d.ID)
		})),
		availableReading:    base(availabilityCheck(func(a availabilityContext, d commandDefinition) string { return readingPageDisabled(a.page, d.ID) })),
		availableQueryRetry: base(availabilityCheck(availableModalTarget), availabilityCheck(func(a availabilityContext, _ commandDefinition) string { return retryQueryDisabled(a.page) })),
		availableModal:      base(availabilityCheck(availableModalTarget)),
		availablePresentation: base(availabilityCheck(func(a availabilityContext, d commandDefinition) string {
			return a.readingPresentationAvailability(d.ID, a.page)
		})),
		availableDiff: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			p := a.page
			if !p.hasDiff() || p.fileJob.Busy || p.detailJob.Busy || p.preview != 0 {
				return "请先打开文本 Diff"
			}
			return ""
		})),
		availableBack: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			if !a.owner.navigation.can(-1) {
				return "没有可返回的位置"
			}
			return ""
		})),
		availableForward: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			if !a.owner.navigation.can(1) {
				return "没有可前进的位置"
			}
			return ""
		})),
		availableUndo: {rules: []availabilityRule{closing, owner, availabilityFinish(func(a availabilityContext, _ commandDefinition) string {
			_, reason := a.undoReady(a.owner, false)
			return reason
		})}},
		availableRedo: {rules: []availabilityRule{closing, owner, availabilityFinish(func(a availabilityContext, _ commandDefinition) string {
			_, reason := a.undoReady(a.owner, true)
			return reason
		})}},
		availableRepositoryOpen: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			if a.chooseJob.Busy || a.exportJob.Busy {
				return "请等待文件对话框结束"
			}
			return ""
		})),
		availableRepoBrowse: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			if !a.repoBrowser.open && !a.catalogBrowserAvailable() {
				return "请先打开仓库浏览窗口"
			}
			return ""
		})),
		availableRestart: {rules: []availabilityRule{closing, owner, availabilityFinish(func(a availabilityContext, _ commandDefinition) string { return a.restartDisabled() })}},
	}
	for _, id := range []feature.AvailabilityID{availableRepoClose, availablePageClose, availablePageRefresh} {
		p := profiles[id]
		p.allowUnavailable = true
		profiles[id] = p
	}
	checks := map[feature.AvailabilityID]map[string]func(*App) string{}
	for _, f := range registeredFeatures() {
		for _, c := range f.commands {
			if c.available == nil {
				continue
			}
			if checks[c.Availability] == nil {
				checks[c.Availability] = map[string]func(*App) string{}
			}
			checks[c.Availability][c.ID] = c.available
		}
	}
	for id, byCommand := range checks {
		if _, exists := profiles[id]; exists {
			panic("duplicate availability rules: " + string(id))
		}
		profiles[id] = base(availabilityCheck(func(a availabilityContext, d commandDefinition) string {
			available := byCommand[d.ID]
			return available(a.App)
		}))
	}
	return profiles
}

func (a *App) registeredCommandAvailability(d commandDefinition) string {
	owner := a.current()
	var target *page
	if owner != nil {
		target = owner.current()
	}
	return (availabilityContext{App: a, owner: owner, page: target}).reason(d)
}

func (a availabilityContext) reason(d commandDefinition) string {
	profile, ok := commandAvailabilityProfiles[d.contract.availability]
	if !ok || len(profile.rules) == 0 {
		return "命令缺少可用合同"
	}
	for _, check := range profile.rules {
		if check == nil {
			return "命令缺少可用合同"
		}
		stop, reason := check(a, d)
		if reason != "" || stop {
			return a.tr(reason)
		}
	}
	return ""
}
