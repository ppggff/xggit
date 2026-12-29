package app

// Cross-feature coordination. Project page reports without advancing any reader.

import (
	"maps"
	"xggit/internal/feature/body"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/files"
	"xggit/internal/feature/history"
	"xggit/internal/feature/pages"
)

func summarizePageWorkspace(f *pageSummary) {
	s := f.target.owner
	p := f.target.page
	page := f.state
	page.ID = p.ID()
	page.Kind = string(p.Kind())
	page.Title = p.Title()
	page.Worktree = p.repo.Path
	page.Active = p == s.current()
	page.RefreshPending = p.refreshPending
	page.ExternalDirty = p.externalDirty
	page.RelatedOrigin = p.relatedOrigin
	page.PrimaryReady = primaryPageReady(p)
}

func summarizePageDiscussion(f *pageSummary) {
	p := f.target.page
	page := f.state
	page.Collaboration = p.collaborationValue()
}

func summarizePageOptions(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	page.RequestedQuery = p.queries.Requested()
	page.EffectiveOptions = a.effectiveReadingOptions(p)
}

func summarizePageSidebar(f *pageSummary) {
	a := f.frame.app
	s := f.target.owner
	p := f.target.page
	page := f.state
	page.Sidebar = a.pageSidebarState(s, p, f.repository.refs)
	page.ReferenceScope = pageReferenceScopeState(p)
}

func summarizePagePreview(f *pageSummary) {
	p := f.target.page
	page := f.state
	page.PreviewResourceRead = p.previewResources.ID()
	page.PreviewResourceError = p.previewResourceError
}

func summarizePageHistory(f *pageSummary) {
	a := f.frame.app
	s := f.target.owner
	p := f.target.page
	page := f.state
	page.Graph = historyGraphState(p)
	page.HistoryColumns = a.historyColumnsState(p)
	v := history.DescribePage(p.Kind(), p.timeline, p.historyIndex, p.OnlyFile(), p.CommitID())
	page.HistoryWindow, page.HistorySearch = v.Window, historySearchState(s, p)
	page.OnlyFile, page.Follow, page.Commit, page.LoadedCommits, page.More = v.OnlyFile, v.Follow, v.Commit, v.Loaded, v.More
}

func summarizePageFiles(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	page.FilesColumns = a.filesColumnsState(p)
	v := files.DescribeList(p.files)
	page.LoadedFiles, page.FilesVisible, page.TreeCollapsed = v.Count, v.Visible, v.Collapsed
}

func summarizePageReading(f *pageSummary) {
	p := f.target.page
	page := f.state
	reading := readingValue(p)
	page.Reading = &reading
	page.AvailableFileSides = detail.AvailableSides(p.ReadingTarget())
	page.AvailableFileViews = availableReadingViews(p)
}

func summarizePageBody(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	page.FileMode = body.FileMode(p.Preview())
	page.Content, f.frame.readerContent = f.frame.readerContent.ForPage(p == f.frame.readerPage, func() *UIContentState { return a.contentUIState(p) })
	page.ImageZoom = p.fileBody.Zoom()
	page.ImageFit = p.fileBody.Fit()
	page.Markdown = markdownUIState(p)
	page.Diff = a.diffUIState(p)
	page.File = p.CurrentPath()
}

func summarizePageQueries(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	page.AppliedCodeQuery = appliedCodeQueryState(p)
	page.FailedQuery = queryFailureState(p)
	page.SearchColumns = a.searchColumnsState(p)
}

func summarizePageBlame(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	page.BlameColumns = a.blameColumnsState(p)
	page.BlameNavigation = a.blameNavigationState(p)
	page.ResultNavigation = resultNavigationState(p)
}

func summarizePageFolders(f *pageSummary) {
	p := f.target.page
	page := f.state
	page.ExpandedDirectories = files.ExpandedFolders(p.files)
}

func summarizePageDetail(f *pageSummary) {
	s := f.target.owner
	p := f.target.page
	page := f.state
	v := detail.Describe(p.info, p.Mode(), p.detail.Next().Mode, s.unavailable.Present(), func() bool { return detailsPanelAvailable(p) })
	page.InfoOpen, page.DetailFocused, page.DetailMode, page.PendingDetailMode = v.Info, v.Focused, v.Mode, v.Pending
	page.ContentMessage, page.DetailsVisible, page.DetailsAvailable = v.Notice, v.Visible, v.Available
}

func summarizePageSelection(f *pageSummary) {
	p := f.target.page
	page := f.state
	page.Comparison = p.Comparison()
	page.Scope = p.Scope()
	page.WorkingCounts = maps.Clone(p.visibleWorkingCounts())
	page.Draft = captureInputs(p)
}

func summarizePageLoading(f *pageSummary) {
	p := f.target.page
	page := f.state
	content := cli.PageContent{
		Pending: p.restorePending(), History: p.timeline.Loaded(), Blame: p.blame.HasContent(), Search: p.search.Shown(),
		Files: p.files.Loaded(), Directory: p.files.Directory() != nil, Source: p.hasSource(), Diff: p.hasDiff(),
		Image: p.hasImage(), Markdown: p.md != nil, Body: p.fileBody.Loaded(), Large: p.fileBody.Large(),
	}
	v := content.Loads(p.primaryJob.LoadStatus(), p.detailJob.LoadStatus(), p.fileJob.LoadStatus(), p.treeJob.LoadStatus(), func() bool { return tagShown(p) })
	page.HistoryState, page.DetailState, page.FileState, page.TreeState = v.History, v.Detail, v.File, v.Tree
}

func summarizePageFileRequest(f *pageSummary) {
	a := f.frame.app
	s := f.target.owner
	p := f.target.page
	page := f.state
	page.FileRequest = a.fileRequestState(s, p)
	page.FilesView = a.filesPage(p).Summary()
}

func summarizePageRevision(f *pageSummary) {
	p := f.target.page
	page := f.state
	page.FileHistoryStart, page.BlameRevision = pages.Revisions(p.Kind(), p.SourceRevision(), p.timeline.TipCount(), p.timeline.Tip)
}

func summarizePageCompare(f *pageSummary) {
	p := f.target.page
	page := f.state
	page.ComparisonOptions = comparisonOptions(p)
}

func summarizePageDirectories(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	page.DirectoryRead = a.folderReadState(p)

	v := files.DescribeDirectories(p.files, p.Kind(), func() string { return fileTreeToken(p) })
	page.DirectoryReadPaused, page.FileDirectories, page.FileTreeToken = v.Paused, v.Folders, v.Token
	page.FileDirectoryCount, page.FileDirectoriesOmitted = v.Count, v.Omitted
}

func summarizePageTag(f *pageSummary) {
	p := f.target.page
	page := f.state
	page.Tag = tagUIState(p)
}

func summarizePageCollections(f *pageSummary) {
	p := f.target.page
	page := f.state
	queryKey, selectionKey := p.observationKeys()
	f.collections = cli.PageCollections(p.Kind(), queryKey, selectionKey, func() { populateHistoryReadingState(page, p) })
}

func summarizePageComments(f *pageSummary) {
	a := f.frame.app
	s := f.target.owner
	p := f.target.page
	page := f.state
	page.WorkingComments = a.workingCommentsUIState(s, p, false)
}

func summarizePageSplits(f *pageSummary) {
	a := f.frame.app
	p := f.target.page
	page := f.state
	v := a.paneSizes(p).Splits(p.Kind(), page.Collaboration.Split)
	page.SearchSplitPercent, page.Collaboration.Split = v.Search, v.Todo
	page.DiffSplitPercent, page.CommitInfoHeight = v.Diff, v.Info
}
