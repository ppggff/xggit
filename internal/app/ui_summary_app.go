package app

// Cross-feature coordination. Project application reports and live task identities.

import (
	"xggit/internal/buildinfo"
	"xggit/internal/feature"
	"xggit/internal/feature/activity"
	"xggit/internal/feature/body"
	"xggit/internal/feature/connections"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/panels"
	"xggit/internal/feature/settings"
)

func summarizeApplication(f *appSummary) {
	a := f.app
	v := f.state
	v.AppVersion = buildinfo.Version
	v.Build = buildinfo.Build
	v.Channel = buildinfo.Channel
	v.Version = UICommandSchema
	v.Error = a.notices.ApplicationError(a.error)
}

func summarizeDiscussion(f *appSummary) {
	a := f.app
	v := f.state
	v.Collaboration = a.collaborationUIState()
}

func summarizeRestart(f *appSummary) {
	a := f.app
	v := f.state
	v.Restart = a.restarts.Status(a.restartHost())
}

func summarizeKeyboard(f *appSummary) {
	a := f.app
	v := f.state
	v.UserShortcuts = a.userShortcutState()
	v.Focus = a.keyboardSnapshot()
}

func summarizeCommands(f *appSummary) {
	a := f.app
	v := f.state
	commands := f.commands

	v.CommandSequences = a.sequenceState()
	run := a.commandRun()
	panel := palette.ObservePanel(a.commandPanel.State, run, a.commandOutputWindow(run).OutputToken())
	v.CommandForm, v.CommandOutput = panel.Form, panel.Output
	v.Commands = commands.Users
	v.CommandLibrary = a.commandLibraryStateFrom(commands)
	v.CommandDefinitions = a.definitionState()
	v.Panels.CommandLibrary = a.commandLibrary.Open()
	v.Panels.Commands = panel.Open
	v.Drafts.CommandID, v.Drafts.CommandArguments = panel.ID, panel.Values
}

func summarizeExport(f *appSummary) {
	a := f.app
	v := f.state
	v.ExportNotice = a.exports.State.Path()
}

func summarizeNotifications(f *appSummary) {
	a := f.app
	v := f.state
	v.Notifications = a.notificationUIState()
}

func summarizeLayout(f *appSummary) {
	a := f.app
	v := f.state
	v.Layout = settings.DescribeLayout(a.prefs.Values(), settings.TitlebarToken(a.settingsHost()), settings.PaneLayout{
		Sidebar: a.prefs.Sidebar, History: a.prefs.History, Files: a.prefs.Files,
		SidebarHidden: a.sidebarHidden(), PreferredHidden: a.prefs.SidebarHidden,
	})
}

func summarizeSettingsSession(f *appSummary) {
	a := f.app
	v := f.state
	v.SettingsSession = a.settings.State.Session()
	v.Panels.Settings = a.settings.State.Open()
}

func summarizeTheme(f *appSummary) {
	a := f.app
	v := f.state
	v.Themes = a.themeList(a.prefs.Language)
	v.ThemePreview = a.themes.State.Previewing()
	v.Panels.ThemeEditor = a.themes.State.Open()
}

func summarizeConnections(f *appSummary) {
	a := f.app
	v := f.state
	v.SSHConnections = connections.Known(a.prefs.SSHProfiles)
	v.Git = a.connections.Program(a.prefs.GitExecutable)
	v.Panels.SSH = a.connections.State.Open()
}

func summarizeAbout(f *appSummary) {
	a := f.app
	v := f.state
	v.About = a.about.state.Summary(a.commandRun())
	v.Panels.About = a.about.state.Open()
}

func summarizeAutomation(f *appSummary) {
	a := f.app
	v := f.state
	v.Automation = a.automationState()
}

func summarizeReaders(f *appSummary) {
	a := f.app
	v := f.state
	if current := a.current(); current != nil {
		f.readerPage = current.current()
	}
	f.readerContent, v.Readers = body.ObserveReaders(f.readerPage != nil,
		func() *UIContentState { return a.contentUIState(f.readerPage) },
		func(content *UIContentState) []UIReaderState { return a.readerStates(f.readerPage, content) })
	v.FilePayloadCache = a.fileCacheUsage()
}

func summarizeSettings(f *appSummary) {
	a := f.app
	v := f.state
	v.SettingsForm = a.settings.Report(a.settingsHost())
}

func summarizeManagement(f *appSummary) {
	a := f.app
	v := f.state
	v.ManagementSection = a.managementDestination()
	v.ManagementRepository, v.ManagementClient = panels.ManagementFilters(v.ManagementSection, a.managementRepoFilter, a.noteManager.Client)
}

func summarizeDrafts(f *appSummary) {
	a := f.app
	v := f.state
	v.DraftForms = a.draftFormStates()
}

func summarizeBrowse(f *appSummary) {
	a := f.app
	v := f.state
	v.RepositoryBrowser = a.browse.Report(a.browseHost())
}

func summarizeOperations(f *appSummary) {
	a := f.app
	v := f.state
	v.Panels.Operations = a.operations.State.Open()
	v.Drafts.OperationFilter = a.operations.State.Query()
	v.Operations = a.operations.Summary(a.operationsHost())
}

func summarizeMessage(f *appSummary) {
	a := f.app
	v := f.state
	v.Panels.CommitMessage = a.messagePanel.Open()
	v.CommitMessage = a.messagePanel.Summary()
}

func summarizeSettingsNumbers(f *appSummary) {
	a := f.app
	v := f.state
	if a.settings.State.Open() {
		v.SettingsNumbers = a.settings.State.Numbers(a.tr)
	}
}

func summarizeNavigator(f *appSummary) {
	a := f.app
	v := f.state
	v.Panels.Navigator = a.navigator.Open()
	v.Drafts.NavigatorQuery = a.navigator.Query()
	v.Navigator = a.navigatorUIState()
}

func summarizeActivity(f *appSummary) {
	a := f.app
	v := f.state
	f.jobs = a.commandJobRefs()
	v.Activity = a.activity.Summary(activityHost{featureHost{a}, f.jobs})
}

func summarizeUpdates(f *appSummary) {
	a := f.app
	v := f.state
	v.Panels.Updates = a.updates.State.Open()
	v.Updates = a.updates.Summary(a.updatesHost())
}

func summarizeCatalog(f *appSummary) {
	a := f.app
	v := f.state
	v.Panels.Catalog = a.catalog.State.Shown().Open
	v.Drafts.RepositoryPath = a.catalog.State.Path()
	v.Catalog = a.catalogUIState()
}

func summarizeLogs(f *appSummary) {
	a := f.app
	v := f.state
	v.Panels.Diagnostics = a.logs.State.Open()
	v.Drafts.DiagnosticQuery = a.logs.State.Query()
	v.Drafts.DiagnosticLevel = a.logs.State.Level()
	v.Diagnostics = a.logs.Summary(a.logsHost())
}

func summarizeVersions(f *appSummary) {
	a := f.app
	v := f.state
	v.VersionFiles = a.versions.Report(a.versionsHost())
}

func summarizeSshProbe(f *appSummary) {
	a := f.app
	v := f.state
	_, server := a.connections.Slots()
	v.SSHProbe = SSHProbeState{Loading: server.Busy, Error: server.Err}
	v.SSHProbe.Endpoint, v.SSHProbe.Info = a.connections.State.Tested()
}

func summarizeThemeDraft(f *appSummary) {
	a := f.app
	v := f.state
	if a.themes.State.Open() {
		draft := a.themes.Report(a.themeHost())
		v.Drafts.ThemeEditor = &draft
	}
}

func summarizeSshDraft(f *appSummary) {
	a := f.app
	v := f.state
	sshDraft := a.connections.State.Form()
	v.Drafts.SSH = &sshDraft
}

func summarizeSettingsDraft(f *appSummary) {
	a := f.app
	v := f.state
	v.Drafts.Settings, v.Drafts.SettingsHistoryLimitText = settings.OpenDraft(a.settings.State)
}

func summarizeJobs(f *appSummary) {
	a := f.app
	v := f.state
	_, follow := a.logs.Slots()
	update := a.updates.Task()
	v.Jobs = activity.JobStates(len(f.jobs), func(i int) (string, bool, bool) {
		ref := f.jobs[i]
		return ref.name, ref.owner == nil, ref.job == follow
	}, func(i int) activity.JobDetails {
		ref := commandJobRef{job: update}
		if i >= 0 {
			ref = f.jobs[i]
		}
		info := activity.JobDetails{Slot: ref.job.Info(), Update: ref.job == update}
		if ref.page != nil {
			info.Page = ref.page.ID()
		} else if ref.owner != nil {
			info.Repository = ref.owner.repo.Identity()
		}
		if task := ref.job.Command; task != nil {
			e := task.Execution
			if v := lifecycleOf(e); v != nil {
				info.Current = &v.state
			} else {
				info.Initial = feature.LifecycleFact.In(e.Kernel.Result.Target)
			}
		}
		return info
	}, func(i int) *UICommandRequest { return a.taskCancelRequest(f.jobs[i]) })
}
