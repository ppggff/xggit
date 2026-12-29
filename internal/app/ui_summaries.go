package app

// Registration. Ordered application, repository, page and display projections.

import (
	"xggit/internal/feature/body"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/external"
	"xggit/internal/feature/operations"
	"xggit/internal/feature/sidebar"
)

type appSummary struct {
	app           *App
	state         *UIStateSnapshot
	mode          cli.Mode
	commands      commandObservation
	readerPage    *page
	readerContent body.ReaderContent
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
	rows  sidebar.Projection
	refs  *sidebar.ReferenceCache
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

type displayTarget struct {
	target observationTarget
	state  *UIPageState
}

type stateSummaries struct {
	application cli.Table[appSummary]
	workspace   cli.Workspace[repositorySummary, pageSummary, displayTarget]
	mask        cli.Table[appSummary]
	unmask      cli.Table[appSummary]
	display     cli.Table[appSummary]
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
	observations.workspace = cli.RegisterWorkspace(cli.WorkspaceEntries[repositorySummary, pageSummary, displayTarget]{
		Repository: []cli.Entry[repositorySummary]{
			{Owner: "source", Fill: summarizeRepositorySource},
			{Owner: "freshness", Fill: summarizeRepositoryFreshness},
			{Owner: "favorites", Fill: summarizeRepositoryFavorites},
			{Owner: "navigation", Fill: summarizeRepositoryNavigation},
			{Owner: "sidebar", Fill: summarizeRepositorySidebar},
			{Owner: "location", Fill: summarizeRepositoryLocation},
			{Owner: "search", Fill: summarizeRepositorySearch},
			{Owner: "scope", Fill: summarizeRepositoryScope},
			{Owner: "catalog", Fill: summarizeRepositoryCatalog},
			{Owner: "recents", Fill: summarizeRepositoryRecents},
		},
		Page: []cli.Entry[pageSummary]{
			{Owner: "workspace", Fill: summarizePageWorkspace},
			{Owner: "discussion", Fill: summarizePageDiscussion},
			{Owner: "options", Fill: summarizePageOptions},
			{Owner: "sidebar", Fill: summarizePageSidebar},
			{Owner: "preview", Fill: summarizePagePreview},
			{Owner: "history", Fill: summarizePageHistory},
			{Owner: "files", Fill: summarizePageFiles},
			{Owner: "reading", Fill: summarizePageReading},
			{Owner: "body", Fill: summarizePageBody},
			{Owner: "queries", Fill: summarizePageQueries},
			{Owner: "blame", Fill: summarizePageBlame},
			{Owner: "folders", Fill: summarizePageFolders},
			{Owner: "detail", Fill: summarizePageDetail},
			{Owner: "selection", Fill: summarizePageSelection},
			{Owner: "loading", Fill: summarizePageLoading},
			{Owner: "file-request", Fill: summarizePageFileRequest},
			{Owner: "revision", Fill: summarizePageRevision},
			{Owner: "compare", Fill: summarizePageCompare},
			{Owner: "directories", Fill: summarizePageDirectories},
			{Owner: "tag", Fill: summarizePageTag},
			{Owner: "collections", Fill: summarizePageCollections},
			{Owner: "comments", Fill: summarizePageComments},
			{Owner: "splits", Fill: summarizePageSplits},
		},
		After: []cli.Entry[repositorySummary]{
			{Owner: "sidebar", Fill: summarizeDirectoryRows},
		},
		Display: []cli.Entry[pageSummary]{
			{Owner: "targets", Fill: displayPageTargets},
			{Owner: "comments", Fill: displayPageComments},
			{Owner: "collections", Fill: displayPageCollections},
		},
	})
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
}
