package app

import "xggit/internal/gitread"

// Ordered pure rules preserve menu explanations as well as admission. A terminal
// rule can explicitly allow a query or delegate the complete domain policy.
// There is no default policy for an unregistered declaration.
type commandAvailability string

// The catalog uses the foreground owner. A bound form supplies its own
// resolved page and arguments without temporarily activating that page.
type availabilityContext struct {
	*App
	owner *session
	page  *page
	args  uiCommandArgs
}
type availabilityRule func(availabilityContext, commandDefinition) (bool, string)
type availabilityProfile struct {
	rules            []availabilityRule
	allowUnavailable bool
}

const (
	availableUserSequence   commandAvailability = "user-sequence-plan"
	availableBase           commandAvailability = "base"
	availableObservation    commandAvailability = "observation"
	availableOutput         commandAvailability = "command-output"
	availableVersionFiles   commandAvailability = "version-files"
	availableDiagnostic     commandAvailability = "diagnostic"
	availableDiagnosticRead commandAvailability = "diagnostic-read"
	availableDiagnosticOpen commandAvailability = "diagnostic-open"
	availableContent        commandAvailability = "content"
	availableUpdates        commandAvailability = "updates"
	availableAboutLink      commandAvailability = "about-link"
	availableCatalogClosure commandAvailability = "catalog-closure"
	availableSharedProfile  commandAvailability = "shared-profile"
	availableCatalogPanel   commandAvailability = "catalog-panel"
	availableCatalog        commandAvailability = "catalog-write"
	availableCatalogEdit    commandAvailability = "catalog-edit"
	availableExecution      commandAvailability = "execution-configuration"
	availableThemeFile      commandAvailability = "theme-file"
	availableThemeEdit      commandAvailability = "theme-edit"
	availableThemeDraft     commandAvailability = "theme-draft"
	availableAnyTask        commandAvailability = "any-task"
	availablePageCreation   commandAvailability = "page-creation"
	availablePageClose      commandAvailability = "page-close"
	availableRepoClose      commandAvailability = "repository-close"
	availablePageRefresh    commandAvailability = "page-refresh"
	availablePageCancel     commandAvailability = "page-cancel"
	availableWorktree       commandAvailability = "working-tree"
	availableHistoryScope   commandAvailability = "history-scope"
	availableHistoryInput   commandAvailability = "history-input"
	availableSettingsOpen   commandAvailability = "settings-open"
	availableSSHOpen        commandAvailability = "ssh-open"
	availableSSHHelp        commandAvailability = "ssh-help"
	availableHistoryFold    commandAvailability = "history-fold"
	availableHistoryLoad    commandAvailability = "history-load"
	availableComparisonSwap commandAvailability = "comparison-swap"
	availableFiles          commandAvailability = "files"
	availableResult         commandAvailability = "result-selection"
	availableReading        commandAvailability = "reading"
	availableQueryRetry     commandAvailability = "query-retry"
	availableModal          commandAvailability = "workspace-modal"
	availablePresentation   commandAvailability = "reading-presentation"
	availableDiff           commandAvailability = "diff-context"
	availableBack           commandAvailability = "back"
	availableForward        commandAvailability = "forward"
	availableUndo           commandAvailability = "undo"
	availableRedo           commandAvailability = "redo"
	availableRepositoryOpen commandAvailability = "repository-open"
	availableRepoBrowse     commandAvailability = "repository-browse"
	availableRestart        commandAvailability = "restart"
)

var commandAvailabilityProfiles map[commandAvailability]availabilityProfile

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
	if a.catalog.job.busy {
		return "请等待仓库验证结束，或关闭管理窗口取消"
	}
	if a.openJob.busy || len(a.openQueue) > 0 {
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

func buildCommandAvailabilityProfiles() map[commandAvailability]availabilityProfile {
	closing, owner, window := availabilityCheck(availableClosing), availabilityCheck(availableOwner), availabilityCheck(availableWindow)
	base := func(extra ...availabilityRule) availabilityProfile {
		return availabilityProfile{rules: append(append([]availabilityRule{closing, owner}, extra...), window)}
	}
	terminal := func(check func(availabilityContext, commandDefinition) string) availabilityProfile {
		return availabilityProfile{rules: []availabilityRule{closing, availabilityFinish(check)}}
	}
	profiles := map[commandAvailability]availabilityProfile{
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
		availableAboutLink: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			if !a.about.open {
				return "请先打开关于 xggit"
			}
			return ""
		})),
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
			if a.chooseJob.busy {
				return "请等待文件选择结束，或先取消"
			}
			return ""
		})),
		availableAnyTask: terminal(func(a availabilityContext, _ commandDefinition) string {
			for _, ref := range a.commandJobRefs() {
				if ref.job.busy {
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
			if !p.sourceJob.busy && !p.locationJob.busy && !p.historyJob.busy && !p.fileJob.busy && !p.detailJob.busy && !p.statsJob.busy && !p.treeJob.busy && !(s.recentJob.busy && jobBelongsToPage(&s.recentJob, p)) && !(s.locateJob.busy && jobBelongsToPage(&s.locateJob, p)) {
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
			if p.restore != nil || p.restoreIdentity != nil || p.restoreDetail != nil {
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
			if a.git.job.busy {
				return "请等待 Git 探测结束，或先取消"
			}
			return ""
		})),
		availableSSHOpen: base(availabilityCheck(func(a availabilityContext, _ commandDefinition) string {
			if a.openJob.busy {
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
			if !p.hasDiff() || p.fileJob.busy || p.detailJob.busy || p.preview != 0 {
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
			if a.chooseJob.busy || a.exportJob.busy {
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
	for _, id := range []commandAvailability{availableRepoClose, availablePageClose, availablePageRefresh} {
		p := profiles[id]
		p.allowUnavailable = true
		profiles[id] = p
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
