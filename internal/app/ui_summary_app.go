// Cross-feature coordination. Project application reports and live task identities.
package app

import (
	"maps"
	"slices"
	"xggit/internal/buildinfo"
	"xggit/internal/feature"
	"xggit/internal/feature/connections"
	"xggit/internal/feature/palette"
	"xggit/internal/feature/settings"
	"xggit/internal/historyview"
	"xggit/internal/preferences"
	"xggit/internal/titlebar"
)

func summarizeApplication(f *appSummary) {
	a := f.app
	v := f.state
	v.AppVersion = buildinfo.Version
	v.Build = buildinfo.Build
	v.Channel = buildinfo.Channel
	v.Version = UICommandSchema
	v.Error = a.applicationError()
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
	runtime := &f.app.commands
	v.CommandSequences = a.sequenceState()
	v.CommandForm = a.commandFormState()
	v.CommandOutput = UICommandOutputState{ProjectionToken: a.commandOutputToken(), Bytes: len(runtime.panel.JSON()), PreviewLimit: palette.PreviewBytes, Limited: runtime.panel.Limited(), Expanded: runtime.panel.Expanded()}
	v.Commands = commands.users
	v.CommandLibrary = a.commandLibraryStateFrom(commands)
	v.CommandDefinitions = a.definitionState()
	v.Panels.CommandLibrary = a.commands.library.Open()
	v.Panels.Commands = runtime.panel.Open()
	v.Drafts.CommandID = runtime.panel.ID()
	v.Drafts.CommandArguments = maps.Clone(runtime.panel.Values())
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
	columns := 2
	if a.prefs.Layout == 1 {
		columns = 1
	}

	v.Layout = UILayoutState{InterfaceZoom: preferences.Zoom(a.prefs.InterfaceZoom), Typefaces: maps.Clone(a.prefs.Typefaces), TitlebarToken: settings.TitlebarToken(a.settingsHost()), ToolbarSlots: titlebar.SlotCount(a.prefs.ToolbarSlots), ToolbarActions: settings.Summary(settings.Ranked(a.prefs.Values)), ToolbarFixedActions: settings.Summary(settings.Fixed(a.prefs.Values)), ToolbarRecentActions: settings.Summary(settings.Latest(a.prefs.Values)), Font: a.prefs.Font, FontSize: a.prefs.FontSize, TabSize: a.prefs.TabSize, SidebarVisible: !a.sidebarHidden(), SidebarPreferredVisible: !a.prefs.SidebarHidden, SidebarWidth: a.prefs.Sidebar, HistoryHeight: a.prefs.History, GraphLaneSpacing: historyview.NormalizeGraphLaneSpacing(a.prefs.GraphLaneSpacing), FilesWidth: a.prefs.Files, Theme: a.prefs.Theme, Language: preferences.Language(a.prefs.Language), ListHoverDisabled: slices.Clone(a.prefs.ListHoverDisabled), DiffMarkerPosition: preferences.Markers(a.prefs.DiffMarkerPosition), AvatarSource: a.prefs.Avatars().Known().Source, AvatarShape: a.prefs.Avatars().Known().Shape, DiffColumns: columns, Wrap: a.prefs.Wrap, DiffWrap: a.prefs.Wrap, SourceWrap: preferences.SourceWraps(a.prefs.Wrap, a.prefs.SourceWrap), BlameWrap: a.prefs.BlameWrap, SearchContextWrap: a.prefs.SearchContextWrap, MarkdownCodeWrap: a.prefs.MarkdownCodeWrap, CommandOutputWrap: a.prefs.CommandOutputWrap, ShowWhitespace: a.prefs.ShowWhitespace, DiffContext: preferences.DiffContext(a.prefs.DiffContext)}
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
	// Share the current page's detached observation with the reader list.
	if current := a.current(); current != nil {
		f.readerPage = current.current()
		f.readerContent = a.contentUIState(f.readerPage)
	}
	v.Readers = a.readerStates(f.readerPage, f.readerContent)
	v.FilePayloadCache = a.fileCache.Usage()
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
	if v.ManagementSection == "drafts" {
		v.ManagementRepository = a.managementRepoFilter()
	}
	if v.ManagementSection == "grants" {
		v.ManagementClient = a.noteManager.Client()
	}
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
	v.CommitMessage = a.commitMessageState()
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
	if a.settings.State.Open() {
		draft := a.settings.State.Form()
		v.Drafts.Settings = &draft
		v.Drafts.SettingsHistoryLimitText = a.settings.State.LimitText()
	}
}

func summarizeJobs(f *appSummary) {
	a := f.app
	v := f.state
	refs := f.jobs
	// The state projection and the activity list share one ordered set of
	// owners and generations. Never retain these references across observations.
	v.Jobs = make([]UIJobState, 0, len(refs))
	addJob := func(ref commandJobRef) {
		j := ref.job
		state := UIJobState{SourceID: j.SourceID, Executor: j.Executor, Name: ref.name, Generation: j.Seq, Loading: j.Busy, Error: j.Err}
		if ref.page != nil {
			state.Owner = ref.page.id
		} else if ref.owner != nil {
			state.Owner = ref.owner.repo.Identity()
		}
		if j != a.updates.Task() && j.Busy {
			state.Cancel = a.taskCancelRequest(ref)
		}
		if j.Command != nil {
			state.ExecutionID = j.Command.Execution.Result.RequestID
			state.ExecutionTaskID = j.Command.Kernel.State.ID
			if v := lifecycleOf(j.Command.Execution); v != nil {
				value := v.state
				state.Lifecycle = &value
			} else if v := feature.LifecycleFact.In(j.Command.Execution.Kernel.Result.Target); v != nil {
				value := *v
				state.Lifecycle = &value
			}
		}
		if j.Binding != nil {
			info := j.Binding.Info()
			state.Binding = &info
		}
		v.Jobs = append(v.Jobs, state)
	}
	for len(refs) > 0 && refs[0].owner == nil {
		if _, follow := a.logs.Slots(); refs[0].job != follow {
			addJob(refs[0])
		}
		refs = refs[1:]
	}
	addJob(commandJobRef{job: a.updates.Task(), name: "updates"})
	for _, ref := range refs {
		if ref.name != "file-statistics" { // Exposed via filesView.statisticsLoading.
			addJob(ref)
		}
	}
}
