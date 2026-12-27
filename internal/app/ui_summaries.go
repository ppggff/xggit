package app

// Registration. Ordered application, repository, page and display projections.

import (
	"xggit/internal/feature/cli"
	"xggit/internal/feature/external"
	"xggit/internal/feature/operations"
)

type appSummary struct {
	app           *App
	state         *UIStateSnapshot
	mode          cli.Mode
	commands      commandObservation
	readerPage    *page
	readerContent *UIContentState
	jobs          []commandJobRef
	// Detached display values that do not participate in the model token.
	readers     []UIReaderState
	operations  operations.Summary
	outputToken string
	freshness   []external.Freshness
}
type repositorySummary struct {
	frame *appSummary
	owner *session
	state *UIRepositoryState
	rows  sidebarRowsProjection
	refs  *sessionReferences
}
type observationTarget struct {
	owner *session
	page  *page
}
type pageSummary struct {
	frame       *appSummary
	repository  *repositorySummary
	target      observationTarget
	state       *UIPageState
	collections pageCollections
}

type stateSummaries struct {
	application cli.Table[appSummary]
	repository  cli.Table[repositorySummary]
	page        cli.Table[pageSummary]
	afterPages  cli.Table[repositorySummary]
	mask        cli.Table[appSummary]
	unmask      cli.Table[appSummary]
	display     cli.Table[appSummary]
	displayPage cli.Table[pageSummary]
}

var observations stateSummaries

func init() {
	observations.application = cli.Register(
		cli.Entry[appSummary]{Owner: "application", Fill: summarizeApplication},
		cli.Entry[appSummary]{Owner: "discussion", Fill: summarizeDiscussion},
		cli.Entry[appSummary]{Owner: "restart", Fill: summarizeRestart},
		cli.Entry[appSummary]{Owner: "keyboard", Fill: summarizeKeyboard},
		cli.Entry[appSummary]{Owner: "commands", Fill: summarizeCommands},
		cli.Entry[appSummary]{Owner: "export", Fill: summarizeExport},
		cli.Entry[appSummary]{Owner: "notifications", Fill: summarizeNotifications},
		cli.Entry[appSummary]{Owner: "layout", Fill: summarizeLayout},
		cli.Entry[appSummary]{Owner: "settings-session", Fill: summarizeSettingsSession},
		cli.Entry[appSummary]{Owner: "theme", Fill: summarizeTheme},
		cli.Entry[appSummary]{Owner: "connections", Fill: summarizeConnections},
		cli.Entry[appSummary]{Owner: "about", Fill: summarizeAbout},
		cli.Entry[appSummary]{Owner: "automation", Fill: summarizeAutomation},
		cli.Entry[appSummary]{Owner: "readers", Fill: summarizeReaders},
		cli.Entry[appSummary]{Owner: "settings", Fill: summarizeSettings},
		cli.Entry[appSummary]{Owner: "management", Fill: summarizeManagement},
		cli.Entry[appSummary]{Owner: "drafts", Fill: summarizeDrafts},
		cli.Entry[appSummary]{Owner: "browse", Fill: summarizeBrowse},
		cli.Entry[appSummary]{Owner: "operations", Fill: summarizeOperations},
		cli.Entry[appSummary]{Owner: "message", Fill: summarizeMessage},
		cli.Entry[appSummary]{Owner: "settings-numbers", Fill: summarizeSettingsNumbers},
		cli.Entry[appSummary]{Owner: "navigator", Fill: summarizeNavigator},
		cli.Entry[appSummary]{Owner: "activity", Fill: summarizeActivity},
		cli.Entry[appSummary]{Owner: "updates", Fill: summarizeUpdates},
		cli.Entry[appSummary]{Owner: "catalog", Fill: summarizeCatalog},
		cli.Entry[appSummary]{Owner: "logs", Fill: summarizeLogs},
		cli.Entry[appSummary]{Owner: "versions", Fill: summarizeVersions},
		cli.Entry[appSummary]{Owner: "ssh-probe", Fill: summarizeSshProbe},
		cli.Entry[appSummary]{Owner: "theme-draft", Fill: summarizeThemeDraft},
		cli.Entry[appSummary]{Owner: "ssh-draft", Fill: summarizeSshDraft},
		cli.Entry[appSummary]{Owner: "settings-draft", Fill: summarizeSettingsDraft},
		cli.Entry[appSummary]{Owner: "jobs", Fill: summarizeJobs},
	)
	observations.repository = cli.Register(
		cli.Entry[repositorySummary]{Owner: "source", Fill: summarizeRepositorySource},
		cli.Entry[repositorySummary]{Owner: "freshness", Fill: summarizeRepositoryFreshness},
		cli.Entry[repositorySummary]{Owner: "favorites", Fill: summarizeRepositoryFavorites},
		cli.Entry[repositorySummary]{Owner: "navigation", Fill: summarizeRepositoryNavigation},
		cli.Entry[repositorySummary]{Owner: "sidebar", Fill: summarizeRepositorySidebar},
		cli.Entry[repositorySummary]{Owner: "location", Fill: summarizeRepositoryLocation},
		cli.Entry[repositorySummary]{Owner: "search", Fill: summarizeRepositorySearch},
		cli.Entry[repositorySummary]{Owner: "scope", Fill: summarizeRepositoryScope},
		cli.Entry[repositorySummary]{Owner: "catalog", Fill: summarizeRepositoryCatalog},
		cli.Entry[repositorySummary]{Owner: "recents", Fill: summarizeRepositoryRecents},
	)
	observations.page = cli.Register(
		cli.Entry[pageSummary]{Owner: "workspace", Fill: summarizePageWorkspace},
		cli.Entry[pageSummary]{Owner: "discussion", Fill: summarizePageDiscussion},
		cli.Entry[pageSummary]{Owner: "options", Fill: summarizePageOptions},
		cli.Entry[pageSummary]{Owner: "sidebar", Fill: summarizePageSidebar},
		cli.Entry[pageSummary]{Owner: "preview", Fill: summarizePagePreview},
		cli.Entry[pageSummary]{Owner: "history", Fill: summarizePageHistory},
		cli.Entry[pageSummary]{Owner: "files", Fill: summarizePageFiles},
		cli.Entry[pageSummary]{Owner: "reading", Fill: summarizePageReading},
		cli.Entry[pageSummary]{Owner: "body", Fill: summarizePageBody},
		cli.Entry[pageSummary]{Owner: "queries", Fill: summarizePageQueries},
		cli.Entry[pageSummary]{Owner: "blame", Fill: summarizePageBlame},
		cli.Entry[pageSummary]{Owner: "folders", Fill: summarizePageFolders},
		cli.Entry[pageSummary]{Owner: "detail", Fill: summarizePageDetail},
		cli.Entry[pageSummary]{Owner: "selection", Fill: summarizePageSelection},
		cli.Entry[pageSummary]{Owner: "loading", Fill: summarizePageLoading},
		cli.Entry[pageSummary]{Owner: "file-request", Fill: summarizePageFileRequest},
		cli.Entry[pageSummary]{Owner: "revision", Fill: summarizePageRevision},
		cli.Entry[pageSummary]{Owner: "compare", Fill: summarizePageCompare},
		cli.Entry[pageSummary]{Owner: "directories", Fill: summarizePageDirectories},
		cli.Entry[pageSummary]{Owner: "tag", Fill: summarizePageTag},
		cli.Entry[pageSummary]{Owner: "collections", Fill: summarizePageCollections},
		cli.Entry[pageSummary]{Owner: "comments", Fill: summarizePageComments},
		cli.Entry[pageSummary]{Owner: "splits", Fill: summarizePageSplits},
	)
	observations.afterPages = cli.Register(
		cli.Entry[repositorySummary]{Owner: "sidebar", Fill: summarizeDirectoryRows},
	)
	observations.mask = cli.Register(
		cli.Entry[appSummary]{Owner: "output-reader", Fill: maskOutputReader},
		cli.Entry[appSummary]{Owner: "operations", Fill: maskOperations},
		cli.Entry[appSummary]{Owner: "output", Fill: maskOutput},
		cli.Entry[appSummary]{Owner: "freshness", Fill: maskFreshness},
	)
	observations.unmask = cli.Register(
		cli.Entry[appSummary]{Owner: "freshness", Fill: unmaskFreshness},
		cli.Entry[appSummary]{Owner: "output", Fill: unmaskOutput},
		cli.Entry[appSummary]{Owner: "operations", Fill: unmaskOperations},
		cli.Entry[appSummary]{Owner: "output-reader", Fill: unmaskOutputReader},
	)
	observations.display = cli.Register(
		cli.Entry[appSummary]{Owner: "progress", Fill: displayProgress},
		cli.Entry[appSummary]{Owner: "commands", Fill: displayCommands},
	)
	observations.displayPage = cli.Register(
		cli.Entry[pageSummary]{Owner: "targets", Fill: displayPageTargets},
		cli.Entry[pageSummary]{Owner: "comments", Fill: displayPageComments},
		cli.Entry[pageSummary]{Owner: "collections", Fill: displayPageCollections},
	)
}
